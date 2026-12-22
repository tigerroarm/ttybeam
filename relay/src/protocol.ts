export const PROTOCOL_VERSION = 1 as const;
export const RELAY_VERSION = "0.3.5";

export const DEFAULT_TTL_SECONDS = 1_800;
export const MAX_TTL_SECONDS = 7_200;
export const MAX_VIEWERS = 8;
export const MAX_FRAME_BYTES = 128 * 1024;
export const HELLO_TIMEOUT_MS = 5_000;
export const HOST_GRACE_MS = 60_000;
export const MAX_HELLO_BYTES = 4_096;
export const MAX_NAME_LENGTH = 128;

export const ROOM_ID_PATTERN = /^[A-Za-z0-9_-]{16}$/;
export const AUTH_PATTERN = /^[0-9a-fA-F]{64}$/;

export const FRAME_HOST_TO_VIEWERS = 0x01;
export const FRAME_VIEWER_TO_HOST = 0x02;
export const FRAME_DIRECTED_TO_VIEWER = 0x03;

export const VIEWER_ID_BYTES = 16;
export const VIEWER_ID_ENCODED_BYTES = 22;
export const VIEWER_ID_PATTERN = /^[A-Za-z0-9_-]{22}$/;
export const SEQ_BYTES = 8;
export const NONCE_BYTES = 12;
export const TAG_BYTES = 16;
export const OUTPUT_HEADER_BYTES = 1 + SEQ_BYTES;
export const INPUT_HEADER_BYTES = 1 + VIEWER_ID_ENCODED_BYTES + SEQ_BYTES;
export const DIRECTED_HEADER_BYTES = 1 + VIEWER_ID_ENCODED_BYTES + SEQ_BYTES;
export const MIN_ENCRYPTED_TRAILER_BYTES = NONCE_BYTES + TAG_BYTES;

export interface ReadyMessage {
  v: typeof PROTOCOL_VERSION;
  t: "ready";
  role: "host" | "viewer";
  room: string;
  viewer_id?: string;
}

export interface PeerMessage {
  v: typeof PROTOCOL_VERSION;
  t: "peer";
  event: "join" | "leave";
  name: string;
  viewer_id?: string;
}

export interface ErrorMessage {
  v: typeof PROTOCOL_VERSION;
  t: "error";
  code: string;
  message: string;
}

export interface HostMessage {
  v: typeof PROTOCOL_VERSION;
  t: "host";
  event: "away" | "back";
}

export type ParsedHello =
  | {
      ok: true;
      role: "host";
      auth: string;
      ttlSeconds: number;
      name: string;
      resume?: string;
      resumeOnly: boolean;
    }
  | {
      ok: true;
      role: "viewer";
      auth: string;
      name: string;
    }
  | {
      ok: false;
      code: string;
      message: string;
    };

export function isRoomId(value: string): boolean {
  return ROOM_ID_PATTERN.test(value);
}

export function isViewerId(value: string): boolean {
  return VIEWER_ID_PATTERN.test(value);
}

export function randomViewerId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(VIEWER_ID_BYTES));
  let binary = "";
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function normalizeTtl(value: unknown): number | null {
  if (value === undefined) {
    return DEFAULT_TTL_SECONDS;
  }
  if (
    typeof value !== "number" ||
    !Number.isInteger(value) ||
    value < 1
  ) {
    return null;
  }
  return Math.min(value, MAX_TTL_SECONDS);
}

export function timingSafeEqualHex(left: string, right: string): boolean {
  if (left.length !== right.length) {
    return false;
  }

  let difference = 0;
  for (let index = 0; index < left.length; index += 1) {
    const leftCode = left.charCodeAt(index);
    const rightCode = right.charCodeAt(index);
    difference |= leftCode ^ rightCode;
  }
  return difference === 0;
}

export function parseHello(raw: string): ParsedHello {
  if (new TextEncoder().encode(raw).byteLength > MAX_HELLO_BYTES) {
    return invalidHello("hello 消息过大");
  }

  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return invalidHello("hello 必须是合法 JSON");
  }

  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    return invalidHello("hello 必须是 JSON 对象");
  }

  const record = value as Record<string, unknown>;
  if (record.v !== PROTOCOL_VERSION) {
    return {
      ok: false,
      code: "unsupported_version",
      message: "仅支持协议版本 1",
    };
  }
  if (record.t !== "hello") {
    return invalidHello("第一条消息必须是 hello");
  }
  if (
    typeof record.auth !== "string" ||
    !AUTH_PATTERN.test(record.auth)
  ) {
    return invalidHello("auth 必须是 64 位十六进制 SHA-256");
  }
  if (record.role !== "host" && record.role !== "viewer") {
    return invalidHello("role 必须是 host 或 viewer");
  }

  const nameResult = parseName(record.name, record.role);
  if (!nameResult.ok) {
    return nameResult;
  }

  const auth = record.auth.toLowerCase();
  if (record.role === "viewer") {
    return { ok: true, role: "viewer", auth, name: nameResult.name };
  }

  const ttlSeconds = normalizeTtl(record.ttl);
  if (ttlSeconds === null) {
    return {
      ok: false,
      code: "invalid_ttl",
      message: "ttl 必须是正整数，最大 7200 秒",
    };
  }

  let resume: string | undefined;
  if (record.resume !== undefined) {
    if (typeof record.resume !== "string" || !AUTH_PATTERN.test(record.resume)) {
      return invalidHello("resume 必须是 64 位十六进制 SHA-256");
    }
    resume = record.resume.toLowerCase();
  }
  if (record.resume_only !== undefined && typeof record.resume_only !== "boolean") {
    return invalidHello("resume_only 必须是布尔值");
  }

  return {
    ok: true,
    role: "host",
    auth,
    ttlSeconds,
    name: nameResult.name,
    ...(resume === undefined ? {} : { resume }),
    resumeOnly: record.resume_only === true,
  };
}

function parseName(
  value: unknown,
  role: "host" | "viewer",
):
  | { ok: true; name: string }
  | { ok: false; code: string; message: string } {
  const fallback = role === "host" ? "主机" : "访客";
  if (value === undefined) {
    return { ok: true, name: fallback };
  }
  if (typeof value !== "string") {
    return invalidHello("name 必须是字符串");
  }

  const name = value.trim();
  if (name.length === 0) {
    return { ok: true, name: fallback };
  }
  if (name.length > MAX_NAME_LENGTH) {
    return invalidHello(`name 最长 ${MAX_NAME_LENGTH} 个字符`);
  }
  return { ok: true, name };
}

function invalidHello(message: string): ParsedHello {
  return { ok: false, code: "invalid_hello", message };
}

export function errorMessage(code: string, message: string): ErrorMessage {
  return { v: PROTOCOL_VERSION, t: "error", code, message };
}

export function jsonResponse(
  body: unknown,
  status = 200,
  extraHeaders?: Record<string, string>,
): Response {
  const headers = new Headers(extraHeaders);
  headers.set("Content-Type", "application/json; charset=utf-8");
  headers.set("Cache-Control", "no-store");
  headers.set("X-Content-Type-Options", "nosniff");
  return new Response(JSON.stringify(body), { status, headers });
}

export function httpError(
  code: string,
  message: string,
  status: number,
  extraHeaders?: Record<string, string>,
): Response {
  return jsonResponse(errorMessage(code, message), status, extraHeaders);
}
