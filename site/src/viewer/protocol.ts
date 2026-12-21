export const FRAME_OUTPUT = 0x01;
export const FRAME_INPUT = 0x02;
export const FRAME_DIRECTED_OUTPUT = 0x03;

export const VIEWER_ID_ENCODED_BYTES = 22;
export const MAX_INPUT_CHUNK_BYTES = 64 * 1024;
export const MAX_INPUT_PAYLOAD_BYTES = 96 * 1024;
export const MAX_FRAME_BYTES = 128 * 1024;

const OUTPUT_INFO = "ttybeam/v1/output";
const INPUT_INFO = "ttybeam/v1/input";
const AAD_PREFIX = "ttybeam/v1/";
const BASE64URL_PATTERN = /^[A-Za-z0-9_-]+={0,2}$/;
const VIEWER_ID_PATTERN = /^[A-Za-z0-9_-]{22}$/;
const WORKSPACE_SESSION_ID_PATTERN = /^[A-Za-z0-9_-]{11}$/;
const ROOM_BYTES = 12;
const SECRET_BYTES = 32;
const NONCE_BYTES = 12;
const TAG_BYTES = 16;
const SEQ_BYTES = 8;
const OUTPUT_HEADER_BYTES = 1 + SEQ_BYTES;
const DIRECTED_HEADER_BYTES = 1 + VIEWER_ID_ENCODED_BYTES + SEQ_BYTES;
const INPUT_HEADER_BYTES = 1 + VIEWER_ID_ENCODED_BYTES + SEQ_BYTES;
const MAX_UINT64 = (1n << 64n) - 1n;
const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder();

export const MAX_SNAPSHOT_CHUNKS = 128;

export type ViewerMode = "read" | "write";

export interface ViewerSession {
  roomId: string;
  outSecret: string;
  inSecret?: string;
  mode: ViewerMode;
}

export type SessionParseError =
  | "missing_room"
  | "missing_key"
  | "invalid_room"
  | "invalid_key";

export type SessionParseResult =
  | { ok: true; session: ViewerSession }
  | { ok: false; error: SessionParseError };

export interface SessionKeys {
  outputKey: CryptoKey;
  inputKey?: CryptoKey;
}

export interface HostFrame {
  t: "workspace" | "session" | "meta" | "snapshot" | "term" | "exit" | string;
  [key: string]: unknown;
}

export interface WorkspaceSessionSummary {
  id: string;
  title: string;
  cols: number;
  rows: number;
  closable?: boolean;
  kind?: string;
}

export interface WorkspaceFrame extends HostFrame {
  t: "workspace";
  name?: string;
  writable: boolean;
  ttl: number;
  sessions: WorkspaceSessionSummary[];
}

export interface SnapshotChunk {
  t: "snapshot";
  seq: number;
  last: boolean;
  d: string;
}

export interface OpenedHostFrame {
  targeted: boolean;
  seq: bigint;
  payload: HostFrame;
}

export type SnapshotAcceptResult =
  | {
      kind: "reset" | "append" | "complete";
      seq: number;
      bytes: Uint8Array;
    }
  | {
      kind: "ignored";
      seq: number;
      reason: "duplicate" | "out_of_order" | "too_many_chunks" | "invalid";
      expectedSeq: number;
    };

function base64UrlToBytes(value: string): Uint8Array {
  if (!BASE64URL_PATTERN.test(value)) {
    throw new Error("invalid_base64url");
  }

  const unpadded = value.replace(/=+$/, "");
  if (unpadded.length % 4 === 1) {
    throw new Error("invalid_base64url");
  }

  const base64 = unpadded.replace(/-/g, "+").replace(/_/g, "/");
  const padded = base64.padEnd(Math.ceil(base64.length / 4) * 4, "=");
  const binary = atob(padded);
  return Uint8Array.from(binary, (character) => character.charCodeAt(0));
}

export function bytesToBase64Url(bytes: Uint8Array): string {
  let binary = "";
  for (let index = 0; index < bytes.length; index += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(index, index + 0x8000));
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function decodeBase64(value: string): Uint8Array {
  const binary = atob(value);
  return Uint8Array.from(binary, (character) => character.charCodeAt(0));
}

export function bytesToBase64(bytes: Uint8Array): string {
  let binary = "";
  for (let index = 0; index < bytes.length; index += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(index, index + 0x8000));
  }
  return btoa(binary);
}

export function isViewerId(value: string): boolean {
  return VIEWER_ID_PATTERN.test(value);
}

export function isWorkspaceSessionId(value: string): boolean {
  return WORKSPACE_SESSION_ID_PATTERN.test(value);
}

export function viewerURLWithoutFragment(pathname: string, search: string): string {
  return `${pathname || "/"}${search}`;
}

export class SnapshotAssembler {
  private active = false;
  private nextSeq = 0;
  private receivedChunks = 0;

  reset(): void {
    this.active = false;
    this.nextSeq = 0;
    this.receivedChunks = 0;
  }

  accept(value: unknown): SnapshotAcceptResult {
    if (!value || typeof value !== "object") {
      return this.ignored(-1, "invalid");
    }

    const candidate = value as Partial<SnapshotChunk>;
    if (
      candidate.t !== "snapshot" ||
      !Number.isInteger(candidate.seq) ||
      (candidate.seq ?? -1) < 0 ||
      typeof candidate.last !== "boolean" ||
      typeof candidate.d !== "string"
    ) {
      return this.ignored(candidate.seq ?? -1, "invalid");
    }

    const seq = candidate.seq as number;

    if (this.active && seq < this.nextSeq) {
      return this.ignored(seq, "duplicate");
    }
    if (this.active && seq > this.nextSeq) {
      return this.ignored(seq, "out_of_order");
    }
    if (!this.active && seq !== 0) {
      return this.ignored(seq, "out_of_order");
    }
    if (this.receivedChunks >= MAX_SNAPSHOT_CHUNKS) {
      return this.ignored(seq, "too_many_chunks");
    }

    let bytes: Uint8Array;
    try {
      bytes = decodeBase64(candidate.d);
    } catch {
      this.reset();
      return this.ignored(seq, "invalid");
    }

    const isFirst = seq === 0;
    if (isFirst) {
      this.active = true;
      this.receivedChunks = 0;
    }

    this.receivedChunks += 1;
    this.nextSeq = seq + 1;

    if (candidate.last) {
      this.active = false;
      this.nextSeq = 0;
      this.receivedChunks = 0;
      return { kind: "complete", seq, bytes };
    }

    return { kind: isFirst ? "reset" : "append", seq, bytes };
  }

  private ignored(
    seq: number,
    reason: "duplicate" | "out_of_order" | "too_many_chunks" | "invalid",
  ): SnapshotAcceptResult {
    return {
      kind: "ignored",
      seq,
      reason,
      expectedSeq: this.active ? this.nextSeq : 0,
    };
  }
}

function assertTokenBytes(token: string, expectedLength: number): void {
  const decoded = base64UrlToBytes(token);
  if (decoded.byteLength !== expectedLength) {
    throw new Error("unexpected_token_length");
  }
}

export function parseViewerSession(
  pathname: string,
  search: string,
  hash: string,
): SessionParseResult {
  let roomId = "";
  const routeMatch = pathname.match(/^\/t\/([^/]+)\/?$/);

  if (routeMatch?.[1] && routeMatch[1] !== "index.html") {
    try {
      roomId = decodeURIComponent(routeMatch[1]);
    } catch {
      return { ok: false, error: "invalid_room" };
    }
  } else {
    roomId = new URLSearchParams(search).get("room") ?? "";
  }

  if (!roomId) {
    return { ok: false, error: "missing_room" };
  }

  try {
    assertTokenBytes(roomId, ROOM_BYTES);
  } catch {
    return { ok: false, error: "invalid_room" };
  }

  const fragment = new URLSearchParams(hash.startsWith("#") ? hash.slice(1) : hash);
  const outSecret = fragment.get("k") ?? "";
  const inSecret = fragment.get("i") ?? undefined;

  if (!outSecret) {
    return { ok: false, error: "missing_key" };
  }

  try {
    assertTokenBytes(outSecret, SECRET_BYTES);
    if (inSecret) {
      assertTokenBytes(inSecret, SECRET_BYTES);
    }
  } catch {
    return { ok: false, error: "invalid_key" };
  }

  return {
    ok: true,
    session: {
      roomId,
      outSecret,
      inSecret,
      mode: inSecret ? "write" : "read",
    },
  };
}

export function isWaveEmbeddedViewer(search: string): boolean {
  return new URLSearchParams(search).get("embed") === "wave";
}

export const DEFAULT_PUBLIC_RELAY = "wss://relay.difan.dpdns.org/ws";
export const FALLBACK_PUBLIC_RELAY = "wss://ttybeam-relay.difanmu.workers.dev/ws";

export function candidateRelayUrls(configuredUrl: string, fallbackUrl: string, roomId: string): string[] {
  const primary = normalizeRelayUrl(configuredUrl, roomId);
  const urls = [primary];
  const fallback = fallbackUrl.trim();
  if (!fallback) {
    return urls;
  }
  try {
    const secondary = normalizeRelayUrl(fallback, roomId);
    const primaryHost = new URL(primary).host;
    const publicHosts = new Set([
      new URL(normalizeRelayUrl(DEFAULT_PUBLIC_RELAY, roomId)).host,
      new URL(normalizeRelayUrl(FALLBACK_PUBLIC_RELAY, roomId)).host,
    ]);
    if (secondary !== primary && publicHosts.has(primaryHost)) {
      urls.push(secondary);
    }
  } catch {
    return urls;
  }
  return urls;
}

export function normalizeRelayUrl(configuredUrl: string, roomId: string): string {
  const trimmed = configuredUrl.trim();
  if (!trimmed) {
    throw new Error("missing_relay_url");
  }

  const normalized = trimmed
    .replace(/^https:\/\//i, "wss://")
    .replace(/^http:\/\//i, "ws://");
  const relayUrl = new URL(normalized);

  if (relayUrl.protocol !== "ws:" && relayUrl.protocol !== "wss:") {
    throw new Error("unsupported_relay_protocol");
  }

  if (!relayUrl.pathname || relayUrl.pathname === "/") {
    relayUrl.pathname = "/ws";
  }

  relayUrl.searchParams.set("room", roomId);
  relayUrl.hash = "";
  return relayUrl.toString();
}

/**
 * Frozen v1 convention: both auth and HKDF consume the UTF-8 base64url token
 * text. Tokens are deliberately not base64url-decoded for either operation.
 */
export async function sha256TextHex(value: string): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", textEncoder.encode(value));
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export async function deriveOutputKeyBytes(secret: string, roomId: string): Promise<Uint8Array> {
  const keyMaterial = await crypto.subtle.importKey(
    "raw",
    textEncoder.encode(secret),
    "HKDF",
    false,
    ["deriveBits"],
  );

  const bits = await crypto.subtle.deriveBits(
    {
      name: "HKDF",
      hash: "SHA-256",
      salt: textEncoder.encode(roomId),
      info: textEncoder.encode(OUTPUT_INFO),
    },
    keyMaterial,
    256,
  );
  return new Uint8Array(bits);
}

async function deriveAesKey(secret: string, roomId: string, info: string): Promise<CryptoKey> {
  const keyMaterial = await crypto.subtle.importKey(
    "raw",
    textEncoder.encode(secret),
    "HKDF",
    false,
    ["deriveBits"],
  );
  const bits = await crypto.subtle.deriveBits(
    {
      name: "HKDF",
      hash: "SHA-256",
      salt: textEncoder.encode(roomId),
      info: textEncoder.encode(info),
    },
    keyMaterial,
    256,
  );

  return crypto.subtle.importKey(
    "raw",
    bits,
    { name: "AES-GCM", length: 256 },
    false,
    ["encrypt", "decrypt"],
  );
}

export async function deriveSessionKeys(
  outSecret: string,
  inSecret: string | undefined,
  roomId: string,
): Promise<SessionKeys> {
  const outputKey = await deriveAesKey(outSecret, roomId, OUTPUT_INFO);
  const inputKey = inSecret ? await deriveAesKey(inSecret, roomId, INPUT_INFO) : undefined;
  return { outputKey, inputKey };
}

export function buildViewerHello(auth: string, name: string): string {
  return JSON.stringify({
    v: 1,
    t: "hello",
    role: "viewer",
    auth,
    name,
  });
}

export function formatSequence(seq: bigint): string {
  if (seq < 0n || seq > MAX_UINT64) {
    throw new Error("sequence_out_of_range");
  }
  return seq.toString(10);
}

export function outputAAD(roomId: string, seq: bigint): Uint8Array {
  return textEncoder.encode(`${AAD_PREFIX}${roomId}/output/${formatSequence(seq)}`);
}

export function directedOutputAAD(roomId: string, viewerId: string, seq: bigint): Uint8Array {
  if (!isViewerId(viewerId)) {
    throw new Error("invalid_viewer_id");
  }
  return textEncoder.encode(
    `${AAD_PREFIX}${roomId}/direct/${viewerId}/${formatSequence(seq)}`,
  );
}

export function inputAAD(roomId: string, viewerId: string, seq: bigint): Uint8Array {
  if (!isViewerId(viewerId)) {
    throw new Error("invalid_viewer_id");
  }
  return textEncoder.encode(
    `${AAD_PREFIX}${roomId}/input/${viewerId}/${formatSequence(seq)}`,
  );
}

function writeSequence(target: Uint8Array, offset: number, seq: bigint): void {
  if (seq < 0n || seq > MAX_UINT64) {
    throw new Error("sequence_out_of_range");
  }
  new DataView(target.buffer, target.byteOffset, target.byteLength).setBigUint64(offset, seq, false);
}

function readSequence(source: Uint8Array, offset: number): bigint {
  return new DataView(source.buffer, source.byteOffset, source.byteLength).getBigUint64(
    offset,
    false,
  );
}

function writeViewerId(target: Uint8Array, offset: number, viewerId: string): void {
  if (!isViewerId(viewerId)) {
    throw new Error("invalid_viewer_id");
  }
  for (let index = 0; index < VIEWER_ID_ENCODED_BYTES; index += 1) {
    target[offset + index] = viewerId.charCodeAt(index);
  }
}

function readViewerId(source: Uint8Array, offset: number): string {
  let viewerId = "";
  for (let index = 0; index < VIEWER_ID_ENCODED_BYTES; index += 1) {
    viewerId += String.fromCharCode(source[offset + index] ?? 0);
  }
  if (!isViewerId(viewerId)) {
    throw new Error("invalid_viewer_id");
  }
  return viewerId;
}

function arrayBufferOf(bytes: Uint8Array): ArrayBuffer {
  const copy = new Uint8Array(bytes.byteLength);
  copy.set(bytes);
  return copy.buffer;
}

export async function sealInputFrame(
  key: CryptoKey,
  payload: unknown,
  roomId: string,
  viewerId: string,
  seq: bigint,
): Promise<Uint8Array> {
  if (!isViewerId(viewerId)) {
    throw new Error("invalid_viewer_id");
  }
  const plaintext = textEncoder.encode(JSON.stringify(payload));
  if (plaintext.byteLength > MAX_INPUT_PAYLOAD_BYTES) {
    throw new Error("input_payload_too_large");
  }

  const nonce = crypto.getRandomValues(new Uint8Array(NONCE_BYTES));
  const header = new Uint8Array(INPUT_HEADER_BYTES);
  header[0] = FRAME_INPUT;
  writeViewerId(header, 1, viewerId);
  writeSequence(header, 1 + VIEWER_ID_ENCODED_BYTES, seq);

  const ciphertext = new Uint8Array(
    await crypto.subtle.encrypt(
      {
        name: "AES-GCM",
        iv: arrayBufferOf(nonce),
        additionalData: arrayBufferOf(inputAAD(roomId, viewerId, seq)),
        tagLength: 128,
      },
      key,
      arrayBufferOf(plaintext),
    ),
  );

  const frame = new Uint8Array(header.byteLength + nonce.byteLength + ciphertext.byteLength);
  frame.set(header, 0);
  frame.set(nonce, header.byteLength);
  frame.set(ciphertext, header.byteLength + nonce.byteLength);
  return frame;
}

export function openOutputSequenceAccepted(lastSeq: bigint | null, seq: bigint): boolean {
  return lastSeq === null || seq > lastSeq;
}

export async function openHostFrame(
  key: CryptoKey,
  frame: Uint8Array,
  roomId: string,
  expectedViewerId: string,
): Promise<OpenedHostFrame> {
  if (frame.byteLength > MAX_FRAME_BYTES) {
    throw new Error("frame_too_large");
  }

  let targeted = false;
  let headerBytes: number;
  let seq: bigint;
  let aad: Uint8Array;

  if (frame[0] === FRAME_OUTPUT) {
    headerBytes = OUTPUT_HEADER_BYTES;
    if (frame.byteLength < headerBytes + NONCE_BYTES + TAG_BYTES) {
      throw new Error("frame_too_short");
    }
    seq = readSequence(frame, 1);
    aad = outputAAD(roomId, seq);
  } else if (frame[0] === FRAME_DIRECTED_OUTPUT) {
    headerBytes = DIRECTED_HEADER_BYTES;
    if (frame.byteLength < headerBytes + NONCE_BYTES + TAG_BYTES) {
      throw new Error("frame_too_short");
    }
    const targetViewerId = readViewerId(frame, 1);
    if (targetViewerId !== expectedViewerId) {
      throw new Error("unexpected_target");
    }
    targeted = true;
    seq = readSequence(frame, 1 + VIEWER_ID_ENCODED_BYTES);
    aad = directedOutputAAD(roomId, targetViewerId, seq);
  } else {
    throw new Error("unexpected_frame_type");
  }

  const nonce = frame.slice(headerBytes, headerBytes + NONCE_BYTES);
  const ciphertext = frame.slice(headerBytes + NONCE_BYTES);
  const plaintext = await crypto.subtle.decrypt(
    {
      name: "AES-GCM",
      iv: arrayBufferOf(nonce),
      additionalData: arrayBufferOf(aad),
      tagLength: 128,
    },
    key,
    arrayBufferOf(ciphertext),
  );

  const parsed: unknown = JSON.parse(textDecoder.decode(plaintext));
  if (!parsed || typeof parsed !== "object" || typeof (parsed as HostFrame).t !== "string") {
    throw new Error("invalid_host_payload");
  }
  return { targeted, seq, payload: parsed as HostFrame };
}

export function buildInputFramePayload(sid: string, text: string): { t: "input"; sid: string; d: string } {
  if (!isWorkspaceSessionId(sid)) {
    throw new Error("invalid_session_id");
  }
  return {
    t: "input",
    sid,
    d: bytesToBase64(textEncoder.encode(text)),
  };
}

export function buildCreateSessionPayload(
  cols: number,
  rows: number,
): { t: "control"; action: "create"; cols: number; rows: number } {
  return {
    t: "control",
    action: "create",
    cols: clampDimension(cols, 20, 320, 100),
    rows: clampDimension(rows, 5, 160, 32),
  };
}

export function buildCloseSessionPayload(
  sid: string,
): { t: "control"; action: "close"; sid: string } {
  if (!isWorkspaceSessionId(sid)) {
    throw new Error("invalid_session_id");
  }
  return { t: "control", action: "close", sid };
}

function clampDimension(value: number, minimum: number, maximum: number, fallback: number): number {
  if (!Number.isFinite(value)) {
    return fallback;
  }
  return Math.max(minimum, Math.min(maximum, Math.round(value)));
}

/**
 * Splits text on code-point boundaries. Every returned chunk is at most
 * maxBytes when encoded as UTF-8, so multi-byte characters never straddle two
 * independently authenticated input frames.
 */
export function splitUtf8Input(
  text: string,
  maxBytes = MAX_INPUT_CHUNK_BYTES,
): string[] {
  if (!Number.isSafeInteger(maxBytes) || maxBytes < 4 || maxBytes > MAX_INPUT_CHUNK_BYTES) {
    throw new Error("invalid_chunk_size");
  }

  const chunks: string[] = [];
  let current = "";
  let currentBytes = 0;

  for (const character of text) {
    const bytes = textEncoder.encode(character).byteLength;
    if (currentBytes + bytes > maxBytes && current.length > 0) {
      chunks.push(current);
      current = "";
      currentBytes = 0;
    }
    current += character;
    currentBytes += bytes;
  }

  if (current.length > 0) {
    chunks.push(current);
  }
  return chunks;
}
