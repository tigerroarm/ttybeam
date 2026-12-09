// A healthy connection gets one quick retry. If the relay or host is still
// unavailable, exponential backoff and jitter spread subsequent attempts.
const retryBaseMs = [250, 1_000, 2_000, 4_000, 8_000, 16_000] as const;
export const RELAY_HANDSHAKE_TIMEOUT_MS = 8_000;
export const WORKSPACE_HANDSHAKE_TIMEOUT_MS = 8_000;

export function reconnectDelayMs(attempt: number, previouslyUsable: boolean, random: number): number {
  const first = previouslyUsable ? 0 : 1;
  const index = Math.min(Math.max(0, Math.floor(attempt)) + first, retryBaseMs.length - 1);
  return Math.round(retryBaseMs[index] * (0.8 + Math.max(0, Math.min(1, random)) * 0.4));
}
