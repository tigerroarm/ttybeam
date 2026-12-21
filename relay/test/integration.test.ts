import { spawn, type ChildProcess } from "node:child_process";
import { randomBytes } from "node:crypto";
import path from "node:path";
import { WebSocket, type RawData } from "ws";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  FRAME_DIRECTED_TO_VIEWER,
  FRAME_HOST_TO_VIEWERS,
  FRAME_VIEWER_TO_HOST,
  MAX_FRAME_BYTES,
  MIN_ENCRYPTED_TRAILER_BYTES,
  VIEWER_ID_ENCODED_BYTES,
} from "../src/protocol";

const PORT = 8_797;
const HTTP_BASE = `http://127.0.0.1:${PORT}`;
const WS_BASE = `ws://127.0.0.1:${PORT}`;

type Received =
  | { kind: "text"; value: string }
  | { kind: "binary"; value: Buffer }
  | { kind: "close"; code: number; reason: string };

interface Ready {
  v: 1;
  t: "ready";
  role: "host" | "viewer";
  room: string;
  viewer_id?: string;
}

interface Peer {
  v: 1;
  t: "peer";
  event: "join" | "leave";
  name: string;
  viewer_id: string;
}

interface RelayError {
  v: 1;
  t: "error";
  code: string;
  message: string;
}

class TestClient {
  private readonly queue: Received[] = [];
  private readonly waiters: Array<() => void> = [];
  private receivedCount = 0;
  private opened = false;
  private openWaiters: Array<() => void> = [];

  constructor(readonly socket: WebSocket) {
    socket.on("open", () => {
      this.opened = true;
      for (const wake of this.openWaiters.splice(0)) {
        wake();
      }
    });
    socket.on("message", (data: RawData, isBinary: boolean) => {
      if (isBinary) {
        this.push({
          kind: "binary",
          value: toBuffer(data),
        });
      } else {
        this.push({ kind: "text", value: data.toString() });
      }
    });
    socket.on("close", (code: number, reason: Buffer) => {
      this.push({ kind: "close", code, reason: reason.toString() });
    });
    socket.on("error", () => {});
  }

  async waitOpen(): Promise<void> {
    if (this.opened) {
      return;
    }
    await new Promise<void>((resolve, reject) => {
      const timer = setTimeout(
        () => reject(new Error("WebSocket open timeout")),
        3_000,
      );
      this.openWaiters.push(() => {
        clearTimeout(timer);
        resolve();
      });
    });
  }

  sendJson(value: unknown): void {
    this.socket.send(JSON.stringify(value));
  }

  sendBinary(value: Uint8Array): void {
    this.socket.send(value);
  }

  async next(timeoutMs = 3_000): Promise<Received> {
    const queued = this.queue.shift();
    if (queued !== undefined) {
      return queued;
    }
    return await new Promise<Received>((resolve, reject) => {
      let wake: (() => void) | undefined;
      const timer = setTimeout(
        () => {
          if (wake !== undefined) {
            const index = this.waiters.indexOf(wake);
            if (index !== -1) {
              this.waiters.splice(index, 1);
            }
          }
          reject(
            new Error(
              `WebSocket message timeout (readyState=${this.socket.readyState}, received=${this.receivedCount})`,
            ),
          );
        },
        timeoutMs,
      );
      wake = () => {
        clearTimeout(timer);
        const item = this.queue.shift();
        if (item === undefined) {
          reject(new Error("WebSocket waiter woke without a message"));
          return;
        }
        resolve(item);
      };
      this.waiters.push(wake);
    });
  }

  async nextJson<T extends object>(
    predicate: (value: T) => boolean,
    timeoutMs = 3_000,
  ): Promise<T> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const item = await this.next(deadline - Date.now());
      if (item.kind === "close") {
        throw new Error(`WebSocket closed: ${item.code} ${item.reason}`);
      }
      if (item.kind !== "text") {
        continue;
      }
      const value = JSON.parse(item.value) as T;
      if (predicate(value)) {
        return value;
      }
    }
    throw new Error("JSON message timeout");
  }

  async nextBinary(timeoutMs = 3_000): Promise<Buffer> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const item = await this.next(deadline - Date.now());
      if (item.kind === "close") {
        throw new Error(`WebSocket closed: ${item.code} ${item.reason}`);
      }
      if (item.kind === "binary") {
        return item.value;
      }
    }
    throw new Error("Binary message timeout");
  }

  async waitClose(timeoutMs = 6_000): Promise<Received & { kind: "close" }> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const item = await this.next(deadline - Date.now());
      if (item.kind === "close") {
        return item;
      }
    }
    throw new Error("WebSocket close timeout");
  }

  hasBinaryQueued(): boolean {
    return this.queue.some((item) => item.kind === "binary");
  }

  close(): void {
    try {
      this.socket.close();
    } catch {}
  }

  private push(item: Received): void {
    this.receivedCount += 1;
    this.queue.push(item);
    for (const wake of this.waiters.splice(0)) {
      wake();
    }
  }
}

let server: ChildProcess | undefined;
let serverLogs = "";

function roomId(): string {
  return randomBytes(12).toString("base64url");
}

function authHash(): string {
  return randomBytes(32).toString("hex");
}

function toBuffer(data: RawData): Buffer {
  if (Buffer.isBuffer(data)) {
    return data;
  }
  if (Array.isArray(data)) {
    return Buffer.concat(data);
  }
  return Buffer.from(data);
}

function viewerFrame(viewerId: string, totalBytes = 80): Buffer {
  const frame = Buffer.alloc(totalBytes, 0x5a);
  frame[0] = FRAME_VIEWER_TO_HOST;
  Buffer.from(viewerId, "ascii").copy(frame, 1);
  return frame;
}

function directedFrame(targetViewerId: string, totalBytes = 96): Buffer {
  const frame = Buffer.alloc(totalBytes, 0x6b);
  frame[0] = FRAME_DIRECTED_TO_VIEWER;
  Buffer.from(targetViewerId, "ascii").copy(frame, 1);
  return frame;
}

function broadcastFrame(totalBytes = 96): Buffer {
  const frame = Buffer.alloc(totalBytes, 0x71);
  frame[0] = FRAME_HOST_TO_VIEWERS;
  return frame;
}

async function assertNoBinary(client: TestClient, timeoutMs = 180): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, timeoutMs));
  expect(client.hasBinaryQueued()).toBe(false);
}

async function connect(room: string): Promise<TestClient> {
  const socket = new WebSocket(`${WS_BASE}/ws?room=${encodeURIComponent(room)}`);
  const client = new TestClient(socket);
  await client.waitOpen();
  return client;
}

async function host(
  room: string,
  auth: string,
  options: { name?: string; ttl?: number; resume?: string; resumeOnly?: boolean } = {},
): Promise<{ client: TestClient; ready: Ready; resume: string }> {
  const resume = options.resume ?? authHash();
  const client = await connect(room);
  client.sendJson({
    v: 1,
    t: "hello",
    role: "host",
    auth,
    name: options.name ?? "host",
    resume,
    ...(options.resumeOnly ? { resume_only: true } : {}),
    ...(options.ttl === undefined ? {} : { ttl: options.ttl }),
  });
  const ready = await client.nextJson<Ready>((value) => value.t === "ready");
  return { client, ready, resume };
}

async function viewer(
  room: string,
  auth: string,
  name = "viewer",
): Promise<{ client: TestClient; ready: Ready }> {
  const client = await connect(room);
  client.sendJson({ v: 1, t: "hello", role: "viewer", auth, name });
  const first = await client.next();
  expect(first.kind).toBe("text");
  if (first.kind !== "text") {
    throw new Error("Expected ready text");
  }
  const ready = JSON.parse(first.value) as Ready;
  expect(ready).toMatchObject({
    v: 1,
    t: "ready",
    role: "viewer",
    room,
  });
  expect(ready.viewer_id).toMatch(/^[A-Za-z0-9_-]{22}$/);
  return { client, ready };
}

async function waitForHealth(): Promise<void> {
  for (let attempt = 0; attempt < 100; attempt += 1) {
    if (server?.exitCode !== null && server?.exitCode !== undefined) {
      throw new Error(`wrangler dev exited early:\n${serverLogs}`);
    }
    try {
      const response = await fetch(`${HTTP_BASE}/healthz`);
      if (response.ok) {
        return;
      }
    } catch {}
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  throw new Error(`wrangler dev did not become ready:\n${serverLogs}`);
}

beforeAll(async () => {
  const wrangler = path.join(
    process.cwd(),
    "node_modules",
    "wrangler",
    "bin",
    "wrangler.js",
  );
  server = spawn(
    process.execPath,
    [
      wrangler,
      "dev",
      "--local",
      "--ip",
      "127.0.0.1",
      "--port",
      String(PORT),
      "--log-level",
      "error",
      "--show-interactive-dev-session=false",
      "--var",
      "HOST_GRACE_MS:400",
    ],
    {
      cwd: process.cwd(),
      env: { ...process.env, CI: "1" },
      stdio: ["ignore", "pipe", "pipe"],
    },
  );
  server.stdout?.on("data", (chunk: Buffer) => {
    serverLogs += chunk.toString();
    if (serverLogs.length > 40_000) {
      serverLogs = serverLogs.slice(-40_000);
    }
  });
  server.stderr?.on("data", (chunk: Buffer) => {
    serverLogs += chunk.toString();
    if (serverLogs.length > 40_000) {
      serverLogs = serverLogs.slice(-40_000);
    }
  });
  await waitForHealth();
});

afterAll(async () => {
  if (server === undefined || server.exitCode !== null) {
    return;
  }
  server.kill("SIGTERM");
  await new Promise<void>((resolve) => {
    const timer = setTimeout(resolve, 3_000);
    server?.once("exit", () => {
      clearTimeout(timer);
      resolve();
    });
  });
});

describe("TTYBeam relay", () => {
  it("serves health and rejects malformed rooms or extra query params", async () => {
    const health = await fetch(`${HTTP_BASE}/healthz`);
    expect(health.status).toBe(200);
    expect(await health.json()).toMatchObject({
      ok: true,
      service: "ttybeam-relay",
      protocol: 1,
    });

    for (const query of ["", "?room=short", "?room=0123456789abcdef&k=leak"]) {
      const response = await fetch(`${HTTP_BASE}/ws${query}`);
      expect(response.status).toBe(400);
      expect(await response.json()).toMatchObject({
        v: 1,
        t: "error",
        code: query.includes("k=") ? "invalid_query" : "invalid_room",
      });
    }
  });

  it("enforces host-first creation, auth, and one host", async () => {
    const room = roomId();
    const auth = authHash();

    const earlyViewer = await connect(room);
    earlyViewer.sendJson({
      v: 1,
      t: "hello",
      role: "viewer",
      auth,
      name: "early",
    });
    expect(
      await earlyViewer.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "room_not_found" });
    await earlyViewer.waitClose();

    const hostSession = await host(room, auth, { name: "工作站" });
    expect(hostSession.ready).toEqual({
      v: 1,
      t: "ready",
      role: "host",
      room,
    });

    const duplicate = await connect(room);
    duplicate.sendJson({
      v: 1,
      t: "hello",
      role: "host",
      auth,
      name: "duplicate",
    });
    expect(
      await duplicate.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "host_exists" });
    await duplicate.waitClose();

    const wrongAuth = await connect(room);
    wrongAuth.sendJson({
      v: 1,
      t: "hello",
      role: "viewer",
      auth: authHash(),
      name: "wrong",
    });
    expect(
      await wrongAuth.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "auth_failed" });
    await wrongAuth.waitClose();

    const viewerSession = await viewer(room, auth, "手机");
    expect(
      await viewerSession.client.nextJson<Peer>(
        (value) =>
          value.t === "peer" &&
          value.event === "join" &&
          value.name === "工作站",
      ),
    ).toMatchObject({ t: "peer", event: "join", name: "工作站" });
    expect(hostSession.client.hasBinaryQueued()).toBe(false);
    await hostSession.client.nextJson<Peer>(
      (value) =>
        value.t === "peer" &&
        value.event === "join" &&
        value.name === "手机",
    );

    viewerSession.client.close();
    await hostSession.client.nextJson<Peer>(
      (value) =>
        value.t === "peer" &&
        value.event === "leave" &&
        value.name === "手机",
    );
    hostSession.client.close();
  });

  it("forwards opaque binary frames in the allowed directions only", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth, { name: "host" });
    const viewerA = await viewer(room, auth, "A");
    const viewerB = await viewer(room, auth, "B");

    const hostFrame = Buffer.alloc(MAX_FRAME_BYTES);
    hostFrame[0] = FRAME_HOST_TO_VIEWERS;
    randomBytes(hostFrame.length - 1).copy(hostFrame, 1);
    hostSession.client.sendBinary(hostFrame);

    expect(await viewerA.client.nextBinary()).toEqual(hostFrame);
    expect(await viewerB.client.nextBinary()).toEqual(hostFrame);

    const inputFrame = viewerFrame(
      viewerA.ready.viewer_id!,
      1 + VIEWER_ID_ENCODED_BYTES + 8 + MIN_ENCRYPTED_TRAILER_BYTES,
    );
    viewerA.client.sendBinary(inputFrame);
    expect(await hostSession.client.nextBinary()).toEqual(inputFrame);

    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(viewerB.client.hasBinaryQueued()).toBe(false);

    hostSession.client.close();
    viewerA.client.close();
    viewerB.client.close();
  });

  it("assigns distinct viewer ids and announces the sender id in peer events", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth, { name: "host" });
    const viewerA = await viewer(room, auth, "A");
    const hostJoinA = await hostSession.client.nextJson<Peer>(
      (value) =>
        value.t === "peer" &&
        value.event === "join" &&
        value.name === "A",
    );
    expect(hostJoinA.viewer_id).toBe(viewerA.ready.viewer_id);

    const viewerB = await viewer(room, auth, "B");
    expect(viewerB.ready.viewer_id).not.toBe(viewerA.ready.viewer_id);
    const existingPeer = await viewerB.client.nextJson<Peer>(
      (value) =>
        value.t === "peer" &&
        value.event === "join" &&
        value.name === "A",
    );
    expect(existingPeer.viewer_id).toBe(viewerA.ready.viewer_id);

    const hostJoinB = await hostSession.client.nextJson<Peer>(
      (value) =>
        value.t === "peer" &&
        value.event === "join" &&
        value.name === "B",
    );
    expect(hostJoinB.viewer_id).toBe(viewerB.ready.viewer_id);

    hostSession.client.close();
    viewerA.client.close();
    viewerB.client.close();
  });

  it("routes a directed output frame only to its target viewer", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth);
    const viewerA = await viewer(room, auth, "A");
    const viewerB = await viewer(room, auth, "B");

    const toA = directedFrame(viewerA.ready.viewer_id!);
    hostSession.client.sendBinary(toA);
    expect(await viewerA.client.nextBinary()).toEqual(toA);
    await assertNoBinary(viewerB.client);

    const toB = directedFrame(viewerB.ready.viewer_id!);
    hostSession.client.sendBinary(toB);
    expect(await viewerB.client.nextBinary()).toEqual(toB);
    await assertNoBinary(viewerA.client);

    const noSuchViewer = directedFrame("ZZZZZZZZZZZZZZZZZZZZZZ");
    hostSession.client.sendBinary(noSuchViewer);
    await assertNoBinary(viewerA.client);
    await assertNoBinary(viewerB.client);

    hostSession.client.close();
    viewerA.client.close();
    viewerB.client.close();
  });

  it("rejects a viewer input frame that spoofs another viewer id", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth);
    const viewerA = await viewer(room, auth, "A");
    const viewerB = await viewer(room, auth, "B");

    viewerA.client.sendBinary(
      viewerFrame(
        viewerB.ready.viewer_id!,
        1 + VIEWER_ID_ENCODED_BYTES + 8 + MIN_ENCRYPTED_TRAILER_BYTES,
      ),
    );
    expect(
      await viewerA.client.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "invalid_frame" });
    await viewerA.client.waitClose();
    await assertNoBinary(hostSession.client);

    hostSession.client.close();
    viewerB.client.close();
  });

  it("rejects wrong-direction directed frames and malformed target ids", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth);
    const viewerA = await viewer(room, auth, "A");

    viewerA.client.sendBinary(directedFrame(viewerA.ready.viewer_id!));
    expect(
      await viewerA.client.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "invalid_frame" });
    await viewerA.client.waitClose();

    const malformed = directedFrame(viewerA.ready.viewer_id!);
    malformed[1] = 0x2f;
    hostSession.client.sendBinary(malformed);
    expect(
      await hostSession.client.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "invalid_frame" });
    await hostSession.client.waitClose();
  });

  it("counts directed headers inside the 128 KiB frame limit", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth);
    const viewerA = await viewer(room, auth, "A");

    const exact = directedFrame(viewerA.ready.viewer_id!, MAX_FRAME_BYTES);
    hostSession.client.sendBinary(exact);
    expect(await viewerA.client.nextBinary()).toEqual(exact);

    const oversized = directedFrame(viewerA.ready.viewer_id!, MAX_FRAME_BYTES + 1);
    hostSession.client.sendBinary(oversized);
    expect(
      await hostSession.client.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "frame_too_large" });
    await hostSession.client.waitClose();
    viewerA.client.close();
  });

  it("rejects wrong-direction frames, text after hello, and oversized frames", async () => {
    const cases = [
      {
        frame: Buffer.from([0x02, 1, 2, 3]),
        code: "invalid_frame",
      },
      {
        frame: Buffer.alloc(128 * 1024 + 1, 0x01),
        code: "frame_too_large",
      },
    ];

    for (const testCase of cases) {
      const room = roomId();
      const auth = authHash();
      const hostSession = await host(room, auth);
      const viewerSession = await viewer(room, auth);
      hostSession.client.sendBinary(testCase.frame);
      expect(
        await hostSession.client.nextJson<RelayError>(
          (value) => value.t === "error",
        ),
      ).toMatchObject({ code: testCase.code });
      expect(
        await viewerSession.client.nextJson<RelayError>(
          (value) => value.t === "error",
        ),
      ).toMatchObject({ code: "room_closed" });
      await hostSession.client.waitClose();
      await viewerSession.client.waitClose();
    }

    const textRoom = roomId();
    const textSession = await host(textRoom, authHash());
    textSession.client.sendJson({ hello: "again" });
    expect(
      await textSession.client.nextJson<RelayError>(
        (value) => value.t === "error",
      ),
    ).toMatchObject({ code: "binary_required" });

    const extendRoom = roomId();
    const extendHost = await host(extendRoom, authHash(), { ttl: 60 });
    extendHost.client.sendJson({ v: 1, t: "extend", ttl: 600 });
    const extended = await extendHost.client.nextJson<{ t: string; ttl: number }>(
      (value) => value.t === "extended",
    );
    expect(extended.ttl).toBeGreaterThan(60);
    expect(extended.ttl).toBeLessThanOrEqual(600);
  });

  it("allows eight viewers and rejects the ninth", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth);
    const viewers: TestClient[] = [];

    for (let index = 0; index < 8; index += 1) {
      const session = await viewer(room, auth, `viewer-${index}`);
      viewers.push(session.client);
    }

    const ninth = await connect(room);
    ninth.sendJson({
      v: 1,
      t: "hello",
      role: "viewer",
      auth,
      name: "viewer-8",
    });
    expect(
      await ninth.nextJson<RelayError>((value) => value.t === "error"),
    ).toMatchObject({ code: "room_full" });
    await ninth.waitClose();

    for (const client of viewers) {
      client.close();
    }
    hostSession.client.close();
  });

  it("lets the same host resume before the room closes", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth);
    const viewerSession = await viewer(room, auth);

    hostSession.client.socket.terminate();
    expect(
      await viewerSession.client.nextJson<{ t: string; event: string }>(
        (value) => value.t === "host",
      ),
    ).toMatchObject({ event: "away" });
    expect(viewerSession.client.socket.readyState).toBe(WebSocket.OPEN);

    const takeover = await connect(room);
    takeover.sendJson({
      v: 1,
      t: "hello",
      role: "host",
      auth,
      name: "viewer-takeover",
    });
    expect(
      await takeover.nextJson<RelayError>((value) => value.t === "error"),
    ).toMatchObject({ code: "auth_failed" });
    await takeover.waitClose();

    const resumed = await host(room, auth, {
      name: "host",
      resume: hostSession.resume,
      resumeOnly: true,
    });
    expect(
      await viewerSession.client.nextJson<{ t: string; event: string }>(
        (value) => value.t === "host",
      ),
    ).toMatchObject({ event: "back" });
    expect(resumed.ready).toMatchObject({
      v: 1,
      t: "ready",
      role: "host",
      room,
    });
    const peer = await resumed.client.nextJson<Peer>((value) => value.t === "peer");
    expect(peer).toMatchObject({
      event: "join",
      viewer_id: viewerSession.ready.viewer_id,
    });

    resumed.client.close();
    expect(
      await viewerSession.client.nextJson<RelayError>(
        (value) => value.t === "error",
        8_000,
      ),
    ).toMatchObject({ code: "room_closed" });
    await viewerSession.client.waitClose();
  });

  it("expires a room at its negotiated TTL", async () => {
    const room = roomId();
    const auth = authHash();
    const hostSession = await host(room, auth, { ttl: 1 });
    const viewerSession = await viewer(room, auth);

    expect(
      await hostSession.client.nextJson<RelayError>(
        (value) => value.t === "error",
        4_000,
      ),
    ).toMatchObject({ code: "room_expired" });
    expect(
      await viewerSession.client.nextJson<RelayError>(
        (value) => value.t === "error",
        4_000,
      ),
    ).toMatchObject({ code: "room_expired" });

    const staleResume = await connect(room);
    staleResume.sendJson({
      v: 1,
      t: "hello",
      role: "host",
      auth,
      name: "stale-resume",
      resume: hostSession.resume,
      resume_only: true,
    });
    expect(
      await staleResume.nextJson<RelayError>((value) => value.t === "error"),
    ).toMatchObject({ code: "room_not_found" });
    await staleResume.waitClose();

    const replacement = await host(room, auth, { name: "after-expiry" });
    expect(replacement.ready).toMatchObject({
      v: 1,
      t: "ready",
      role: "host",
      room,
    });
    replacement.client.close();
  });

  it("closes sockets that do not send hello within five seconds", async () => {
    const room = roomId();
    const client = await connect(room);
    expect(
      await client.nextJson<RelayError>(
        (value) => value.t === "error",
        6_000,
      ),
    ).toMatchObject({ code: "hello_timeout" });

    for (let attempt = 0; attempt < 80; attempt += 1) {
      if (client.socket.readyState !== WebSocket.OPEN) {
        break;
      }
      await new Promise((resolve) => setTimeout(resolve, 25));
    }
    expect(client.socket.readyState).not.toBe(WebSocket.OPEN);
    client.socket.terminate();
  });
});
