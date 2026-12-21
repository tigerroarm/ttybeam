import { describe, expect, it } from "vitest";
import {
  DEFAULT_TTL_SECONDS,
  isRoomId,
  isViewerId,
  MAX_TTL_SECONDS,
  normalizeTtl,
  parseHello,
  randomViewerId,
  timingSafeEqualHex,
} from "../src/protocol";

const AUTH = "a".repeat(64);

describe("protocol validation", () => {
  it("accepts only 12-byte base64url room ids", () => {
    expect(isRoomId("0123456789abcdef")).toBe(true);
    expect(isRoomId("AbCdEfGhIjKlMnOp")).toBe(true);
    expect(isRoomId("0123456789abcde")).toBe(false);
    expect(isRoomId("0123456789abcdefg")).toBe(false);
    expect(isRoomId("0123456789abcde=")).toBe(false);
    expect(isRoomId("0123456789abcde/")).toBe(false);
  });

  it("generates unpredictable 16-byte base64url viewer ids with a strict cap", () => {
    const first = randomViewerId();
    const second = randomViewerId();
    expect(first).toMatch(/^[A-Za-z0-9_-]{22}$/);
    expect(second).toMatch(/^[A-Za-z0-9_-]{22}$/);
    expect(first).not.toBe(second);
    expect(isViewerId(first)).toBe(true);
    expect(isViewerId("")).toBe(false);
    expect(isViewerId(first.slice(0, -1))).toBe(false);
    expect(isViewerId(`${first}A`)).toBe(false);
    expect(isViewerId(`${first.slice(0, -1)}=`)).toBe(false);
  });

  it("defaults and caps TTL", () => {
    expect(normalizeTtl(undefined)).toBe(DEFAULT_TTL_SECONDS);
    expect(normalizeTtl(60)).toBe(60);
    expect(normalizeTtl(MAX_TTL_SECONDS + 1)).toBe(MAX_TTL_SECONDS);
    expect(normalizeTtl(0)).toBeNull();
    expect(normalizeTtl(-1)).toBeNull();
    expect(normalizeTtl(1.5)).toBeNull();
    expect(normalizeTtl("1800")).toBeNull();
  });

  it("parses host and viewer hello without touching the auth input", () => {
    const host = parseHello(
      JSON.stringify({
        v: 1,
        t: "hello",
        role: "host",
        auth: AUTH,
        name: "工作站",
      }),
    );
    expect(host).toEqual({
      ok: true,
      role: "host",
      auth: AUTH,
      ttlSeconds: DEFAULT_TTL_SECONDS,
      name: "工作站",
      resumeOnly: false,
    });

    const viewer = parseHello(
      JSON.stringify({
        v: 1,
        t: "hello",
        role: "viewer",
        auth: AUTH.toUpperCase(),
        name: "手机",
      }),
    );
    expect(viewer).toEqual({
      ok: true,
      role: "viewer",
      auth: AUTH,
      name: "手机",
    });
  });

  it("rejects malformed hello values and clamps valid max TTL", () => {
    expect(parseHello("not json")).toMatchObject({
      ok: false,
      code: "invalid_hello",
    });
    expect(
      parseHello(
        JSON.stringify({
          v: 2,
          t: "hello",
          role: "host",
          auth: AUTH,
        }),
      ),
    ).toMatchObject({ ok: false, code: "unsupported_version" });
    expect(
      parseHello(
        JSON.stringify({
          v: 1,
          t: "hello",
          role: "host",
          auth: "not-a-hash",
        }),
      ),
    ).toMatchObject({ ok: false, code: "invalid_hello" });

    const cappedHost = parseHello(
      JSON.stringify({
        v: 1,
        t: "hello",
        role: "host",
        auth: AUTH,
        ttl: MAX_TTL_SECONDS * 10,
      }),
    );
    expect(cappedHost).toMatchObject({
      ok: true,
      role: "host",
      ttlSeconds: MAX_TTL_SECONDS,
    });
  });

  it("compares hashes without early exits", () => {
    expect(timingSafeEqualHex(AUTH, AUTH)).toBe(true);
    expect(timingSafeEqualHex(AUTH, `b${AUTH.slice(1)}`)).toBe(false);
    expect(timingSafeEqualHex(AUTH, AUTH.slice(1))).toBe(false);
  });
});
