import { describe, expect, it } from "vitest";
import { reconnectDelayMs } from "./connection-policy";

describe("viewer reconnect backoff", () => {
  it("helps a viewer recover from a short drop without synchronized retries", () => {
    expect(reconnectDelayMs(0, true, 0)).toBe(200);
    expect(reconnectDelayMs(0, true, 1)).toBe(300);
  });

  it("backs off slower handshakes and caps persistent failures", () => {
    expect(reconnectDelayMs(0, false, 0.5)).toBe(1_000);
    expect(reconnectDelayMs(2, true, 0.5)).toBe(2_000);
    expect(reconnectDelayMs(20, false, 0.5)).toBe(16_000);
  });
});
