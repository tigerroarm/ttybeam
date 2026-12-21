import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import {
  FRAME_DIRECTED_OUTPUT,
  FRAME_INPUT,
  FRAME_OUTPUT,
  MAX_FRAME_BYTES,
  MAX_INPUT_CHUNK_BYTES,
  SnapshotAssembler,
  buildInputFramePayload,
  bytesToBase64Url,
  deriveOutputKeyBytes,
  deriveSessionKeys,
  directedOutputAAD,
  formatSequence,
  inputAAD,
  isViewerId,
  isWaveEmbeddedViewer,
  candidateRelayUrls,
  normalizeRelayUrl,
  openHostFrame,
  openOutputSequenceAccepted,
  outputAAD,
  parseViewerSession,
  sealInputFrame,
  sha256TextHex,
  splitUtf8Input,
  viewerURLWithoutFragment,
} from "./protocol";

const roomBytes = Uint8Array.from({ length: 12 }, (_, index) => index);
const outSecretBytes = Uint8Array.from({ length: 32 }, (_, index) => index + 10);
const inSecretBytes = Uint8Array.from({ length: 32 }, (_, index) => index + 50);
const roomId = bytesToBase64Url(roomBytes);
const outSecret = bytesToBase64Url(outSecretBytes);
const inSecret = bytesToBase64Url(inSecretBytes);
const fragment = `#k=${outSecret}&i=${inSecret}`;
const viewerA = "AAAAAAAAAAAAAAAAAAAAAA";
const viewerB = "BBBBBBBBBBBBBBBBBBBBBB";
const sessionId = "AAAAAAAAAAA";

function arrayBufferOf(bytes: Uint8Array): ArrayBuffer {
  const copy = new Uint8Array(bytes.byteLength);
  copy.set(bytes);
  return copy.buffer;
}

async function sealHostFrame(
  key: CryptoKey,
  type: typeof FRAME_OUTPUT | typeof FRAME_DIRECTED_OUTPUT,
  seq: bigint,
  target: string,
  payload: unknown,
): Promise<Uint8Array> {
  const headerLength = type === FRAME_OUTPUT ? 9 : 31;
  const header = new Uint8Array(headerLength);
  header[0] = type;
  if (type === FRAME_DIRECTED_OUTPUT) {
    for (let index = 0; index < target.length; index += 1) {
      header[1 + index] = target.charCodeAt(index);
    }
  }
  const sequenceOffset = type === FRAME_OUTPUT ? 1 : 23;
  new DataView(header.buffer).setBigUint64(sequenceOffset, seq, false);

  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const aad =
    type === FRAME_OUTPUT
      ? outputAAD(roomId, seq)
      : directedOutputAAD(roomId, target, seq);
  const ciphertext = new Uint8Array(
    await crypto.subtle.encrypt(
      {
        name: "AES-GCM",
        iv: arrayBufferOf(nonce),
        additionalData: arrayBufferOf(aad),
        tagLength: 128,
      },
      key,
      new TextEncoder().encode(JSON.stringify(payload)),
    ),
  );

  const frame = new Uint8Array(header.length + nonce.length + ciphertext.length);
  frame.set(header);
  frame.set(nonce, header.length);
  frame.set(ciphertext, header.length + nonce.length);
  return frame;
}

describe("viewer session parsing and fragment hygiene", () => {
  it("reads /t/<room> and separates read-only from writable fragments", () => {
    const readResult = parseViewerSession(`/t/${roomId}`, "", `#k=${outSecret}`);
    expect(readResult).toEqual({
      ok: true,
      session: { roomId, outSecret, mode: "read" },
    });

    const writeResult = parseViewerSession(`/t/${roomId}`, "", fragment);
    expect(writeResult).toEqual({
      ok: true,
      session: { roomId, outSecret, inSecret, mode: "write" },
    });
  });

  it("builds a fragment-free URL after the key has been consumed", () => {
    expect(viewerURLWithoutFragment(`/t/${roomId}`, "?from=test")).toBe(
      `/t/${roomId}?from=test`,
    );
    expect(viewerURLWithoutFragment("", "")).toBe("/");
    expect(viewerURLWithoutFragment(`/t/${roomId}`, "")).not.toContain("#");
  });

  it("keeps the fragment when the viewer is embedded in Wave", () => {
    expect(isWaveEmbeddedViewer("?embed=wave")).toBe(true);
    expect(isWaveEmbeddedViewer("?embed=wave&lang=zh-CN")).toBe(true);
    expect(isWaveEmbeddedViewer("")).toBe(false);
    expect(isWaveEmbeddedViewer("?embed=other")).toBe(false);
  });

  it("uses the room query fallback for static 404 hosting", () => {
    const result = parseViewerSession("/t/index.html", `?room=${roomId}`, fragment);
    expect(result.ok).toBe(true);
    if (result.ok) {
      expect(result.session.roomId).toBe(roomId);
      expect(result.session.mode).toBe("write");
    }
  });

  it("rejects missing and malformed keys without reflecting secrets", () => {
    expect(parseViewerSession(`/t/${roomId}`, "", "")).toEqual({
      ok: false,
      error: "missing_key",
    });
    expect(parseViewerSession(`/t/${roomId}`, "", "#k=not-a-32-byte-secret")).toEqual({
      ok: false,
      error: "invalid_key",
    });
    expect(parseViewerSession("/t/not-a-room", "", `#k=${outSecret}`)).toEqual({
      ok: false,
      error: "invalid_room",
    });
  });

  it("accepts exactly 22-character relay viewer ids", () => {
    expect(isViewerId(viewerA)).toBe(true);
    expect(isViewerId("abcdefghijklmnopqrstuv")).toBe(true);
    expect(isViewerId("0123456789-_ABCDEFGHIJ")).toBe(true);
    for (const invalid of ["", "short", `${viewerA}A`, `${viewerA}=`, "AAAAAAAAAAAAAAAAAAAAA/"]) {
      expect(isViewerId(invalid)).toBe(false);
    }
  });
});

describe("relay URL normalization", () => {
  it("upgrades https to wss and appends the room query", () => {
    const url = new URL(normalizeRelayUrl("https://relay.example/ws", roomId));
    expect(url.protocol).toBe("wss:");
    expect(url.pathname).toBe("/ws");
    expect(url.searchParams.get("room")).toBe(roomId);
  });

  it("keeps ws for local self-hosting and defaults to /ws", () => {
    const url = new URL(normalizeRelayUrl("http://localhost:8787", roomId));
    expect(url.protocol).toBe("ws:");
    expect(url.pathname).toBe("/ws");
  });

  it("adds the documented fallback only for the default public relay", () => {
    const defaults = candidateRelayUrls(
      "wss://relay.difan.dpdns.org/ws",
      "wss://ttybeam-relay.difanmu.workers.dev/ws",
      roomId,
    );
    expect(defaults).toHaveLength(2);
    expect(defaults[0]).toContain("relay.difan.dpdns.org");
    expect(defaults[1]).toContain("ttybeam-relay.difanmu.workers.dev");

    const workersDev = candidateRelayUrls(
      "wss://ttybeam-relay.difanmu.workers.dev/ws",
      "wss://relay.difan.dpdns.org/ws",
      roomId,
    );
    expect(workersDev).toHaveLength(2);
    expect(workersDev[0]).toContain("ttybeam-relay.difanmu.workers.dev");
    expect(workersDev[1]).toContain("relay.difan.dpdns.org");

    const custom = candidateRelayUrls(
      "wss://relay.example/ws",
      "wss://ttybeam-relay.difanmu.workers.dev/ws",
      roomId,
    );
    expect(custom).toHaveLength(1);
  });
});

describe("frozen v1 crypto and AAD convention", () => {
  it("matches the Go output-key vector with UTF-8 token text as HKDF input", async () => {
    const key = await deriveOutputKeyBytes(
      "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
      "AbCdEfGhIjKlMnOp",
    );
    const hex = Array.from(key, (byte) => byte.toString(16).padStart(2, "0")).join("");

    expect(hex).toBe(
      "467dd6d3ceda7e43b794bde8cd9dc969538d5814bb0cf2ffcc60b906c9236a06",
    );
  });

  it("auth hashes UTF-8 bytes of the base64url out_secret text, never decoded bytes", async () => {
    const auth = await sha256TextHex(outSecret);
    const expected = createHash("sha256").update(outSecret, "utf8").digest("hex");
    const decodedVariant = createHash("sha256").update(outSecretBytes).digest("hex");

    expect(auth).toBe(expected);
    expect(auth).not.toBe(decodedVariant);
    expect(auth).toMatch(/^[0-9a-f]{64}$/);
  });

  it("derives canonical decimal-sequence AADs matching Go", () => {
    const decoder = new TextDecoder();
    expect(decoder.decode(outputAAD("AbCdEfGhIjKlMnOp", 42n))).toBe(
      "ttybeam/v1/AbCdEfGhIjKlMnOp/output/42",
    );
    expect(decoder.decode(directedOutputAAD("AbCdEfGhIjKlMnOp", viewerA, 9001n))).toBe(
      `ttybeam/v1/AbCdEfGhIjKlMnOp/direct/${viewerA}/9001`,
    );
    expect(decoder.decode(inputAAD("AbCdEfGhIjKlMnOp", viewerA, 0n))).toBe(
      `ttybeam/v1/AbCdEfGhIjKlMnOp/input/${viewerA}/0`,
    );
    expect(formatSequence(0n)).toBe("0");
    expect(() => formatSequence(-1n)).toThrow("sequence_out_of_range");
    expect(() => formatSequence(1n << 64n)).toThrow("sequence_out_of_range");
  });

  it("opens broadcast and directed host frames and exposes the outer sequence", async () => {
    const { outputKey } = await deriveSessionKeys(outSecret, inSecret, roomId);
    const broadcast = await sealHostFrame(
      outputKey,
      FRAME_OUTPUT,
      10n,
      "",
      { t: "term", d: "aGk=" },
    );
    await expect(openHostFrame(outputKey, broadcast, roomId, viewerA)).resolves.toEqual({
      targeted: false,
      seq: 10n,
      payload: { t: "term", d: "aGk=" },
    });

    const directed = await sealHostFrame(
      outputKey,
      FRAME_DIRECTED_OUTPUT,
      11n,
      viewerA,
      { t: "snapshot", seq: 0, last: true, d: "" },
    );
    await expect(openHostFrame(outputKey, directed, roomId, viewerA)).resolves.toEqual({
      targeted: true,
      seq: 11n,
      payload: { t: "snapshot", seq: 0, last: true, d: "" },
    });
  });

  it("rejects stale output sequences and accepts only a new-connection baseline", () => {
    expect(openOutputSequenceAccepted(null, 999n)).toBe(true);
    expect(openOutputSequenceAccepted(9n, 10n)).toBe(true);
    expect(openOutputSequenceAccepted(10n, 10n)).toBe(false);
    expect(openOutputSequenceAccepted(10n, 9n)).toBe(false);
  });

  it("rejects a directed replay whose target is the wrong viewer", async () => {
    const { outputKey } = await deriveSessionKeys(outSecret, undefined, roomId);
    const frame = await sealHostFrame(
      outputKey,
      FRAME_DIRECTED_OUTPUT,
      4n,
      viewerB,
      { t: "meta", cols: 80, rows: 24 },
    );
    await expect(openHostFrame(outputKey, frame, roomId, viewerA)).rejects.toThrow(
      "unexpected_target",
    );
  });

  it("rejects a tampered frame instead of rendering unauthenticated bytes", async () => {
    const { outputKey } = await deriveSessionKeys(outSecret, undefined, roomId);
    const frame = await sealHostFrame(outputKey, FRAME_OUTPUT, 0n, "", {
      t: "term",
      d: "aGk=",
    });
    frame[frame.length - 1] ^= 0xff;

    await expect(openHostFrame(outputKey, frame, roomId, viewerA)).rejects.toThrow();
  });

  it("rejects frames beyond the relay limit before decrypting", async () => {
    const { outputKey } = await deriveSessionKeys(outSecret, undefined, roomId);
    const frame = new Uint8Array(MAX_FRAME_BYTES + 1);
    frame[0] = FRAME_OUTPUT;
    await expect(openHostFrame(outputKey, frame, roomId, viewerA)).rejects.toThrow(
      "frame_too_large",
    );
  });
});

describe("input encryption and chunking", () => {
  it("seals input with the viewer id and per-connection sequence in both header and AAD", async () => {
    const { inputKey } = await deriveSessionKeys(outSecret, inSecret, roomId);
    expect(inputKey).toBeDefined();
    if (!inputKey) {
      return;
    }

    const frame = await sealInputFrame(
      inputKey,
      buildInputFramePayload(sessionId, "你好\r"),
      roomId,
      viewerA,
      0n,
    );
    expect(frame[0]).toBe(FRAME_INPUT);
    expect(new TextDecoder().decode(frame.slice(1, 23))).toBe(viewerA);
    expect(new DataView(frame.buffer).getBigUint64(23, false)).toBe(0n);

    const plaintext = await crypto.subtle.decrypt(
      {
        name: "AES-GCM",
        iv: arrayBufferOf(frame.slice(31, 43)),
        additionalData: arrayBufferOf(inputAAD(roomId, viewerA, 0n)),
        tagLength: 128,
      },
      inputKey,
      arrayBufferOf(frame.slice(43)),
    );
    expect(JSON.parse(new TextDecoder().decode(plaintext))).toEqual({
      t: "input",
      sid: sessionId,
      d: "5L2g5aW9DQ==",
    });

    const sequenceTampered = frame.slice();
    new DataView(sequenceTampered.buffer).setBigUint64(23, 1n, false);
    await expect(
      crypto.subtle.decrypt(
        {
          name: "AES-GCM",
          iv: arrayBufferOf(sequenceTampered.slice(31, 43)),
          additionalData: arrayBufferOf(inputAAD(roomId, viewerA, 1n)),
          tagLength: 128,
        },
        inputKey,
        arrayBufferOf(sequenceTampered.slice(43)),
      ),
    ).rejects.toThrow();
  });

  it("splits large input on UTF-8 code-point boundaries and preserves order", () => {
    const text = `${"你".repeat(23_000)}😀${"a".repeat(1_500)}`;
    const chunks = splitUtf8Input(text);
    expect(chunks.length).toBeGreaterThan(1);
    expect(chunks.join("")).toBe(text);

    for (const chunk of chunks) {
      expect(new TextEncoder().encode(chunk).byteLength).toBeLessThanOrEqual(
        MAX_INPUT_CHUNK_BYTES,
      );
      expect(chunk).not.toContain("\uFFFD");
    }
    expect(chunks.every((chunk) => chunk.length > 0)).toBe(true);
  });

  it("keeps a maximum encrypted input frame below the relay limit", async () => {
    const { inputKey } = await deriveSessionKeys(outSecret, inSecret, roomId);
    if (!inputKey) {
      throw new Error("input key missing");
    }
    const chunk = "a".repeat(MAX_INPUT_CHUNK_BYTES);
    const frame = await sealInputFrame(
      inputKey,
      buildInputFramePayload(sessionId, chunk),
      roomId,
      viewerA,
      0n,
    );
    expect(frame.byteLength).toBeLessThan(MAX_FRAME_BYTES);
  });
});

describe("snapshot assembly", () => {
  it("treats an empty snapshot replay as complete at seq 0", () => {
    const assembler = new SnapshotAssembler();
    const result = assembler.accept({
      t: "snapshot",
      seq: 0,
      last: true,
      d: "",
    });

    expect(result).toEqual({
      kind: "complete",
      seq: 0,
      bytes: new Uint8Array(),
    });
  });

  it("assembles multi-chunk snapshots in sequence and ignores duplicates or gaps", () => {
    const assembler = new SnapshotAssembler();
    const first = assembler.accept({
      t: "snapshot",
      seq: 0,
      last: false,
      d: "aGVs",
    });
    expect(first).toMatchObject({ kind: "reset", seq: 0 });

    const duplicate = assembler.accept({
      t: "snapshot",
      seq: 0,
      last: false,
      d: "aGVs",
    });
    expect(duplicate).toMatchObject({
      kind: "ignored",
      reason: "duplicate",
      expectedSeq: 1,
    });

    const gap = assembler.accept({
      t: "snapshot",
      seq: 2,
      last: true,
      d: "bG8=",
    });
    expect(gap).toMatchObject({
      kind: "ignored",
      reason: "out_of_order",
      expectedSeq: 1,
    });

    const second = assembler.accept({
      t: "snapshot",
      seq: 1,
      last: true,
      d: "bG8=",
    });
    expect(second).toMatchObject({ kind: "complete", seq: 1 });
    if (second.kind !== "ignored") {
      expect(new TextDecoder().decode(second.bytes)).toBe("lo");
    }
  });

  it("caps snapshot replay at 128 chunks and reports a recoverable protocol error", () => {
    const assembler = new SnapshotAssembler();
    for (let seq = 0; seq < 128; seq += 1) {
      const result = assembler.accept({
        t: "snapshot",
        seq,
        last: false,
        d: "",
      });
      expect(result.kind).toBe(seq === 0 ? "reset" : "append");
    }

    const overflow = assembler.accept({
      t: "snapshot",
      seq: 128,
      last: true,
      d: "",
    });
    expect(overflow).toMatchObject({
      kind: "ignored",
      reason: "too_many_chunks",
    });
  });
});
