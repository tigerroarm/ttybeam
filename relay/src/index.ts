import { Room } from "./room";
import {
  httpError,
  isRoomId,
  jsonResponse,
  PROTOCOL_VERSION,
  RELAY_VERSION,
} from "./protocol";

export { Room };

export default {
  async fetch(request, env): Promise<Response> {
    const url = new URL(request.url);

    if (url.pathname === "/healthz") {
      if (request.method !== "GET") {
        return httpError("method_not_allowed", "仅支持 GET", 405, {
          Allow: "GET",
        });
      }
      return jsonResponse({
        ok: true,
        service: "ttybeam-relay",
        version: RELAY_VERSION,
        protocol: PROTOCOL_VERSION,
      });
    }

    if (url.pathname !== "/ws") {
      return httpError("not_found", "接口不存在", 404);
    }
    if (request.method !== "GET") {
      return httpError("method_not_allowed", "仅支持 GET", 405, {
        Allow: "GET",
      });
    }

    const rooms = url.searchParams.getAll("room");
    const room = rooms[0];
    if (rooms.length !== 1 || room === undefined || !isRoomId(room)) {
      return httpError(
        "invalid_room",
        "room 必须是 12 字节随机数对应的 16 位 base64url",
        400,
      );
    }

    for (const key of url.searchParams.keys()) {
      if (key !== "room") {
        return httpError(
          "invalid_query",
          "仅允许 room 查询参数，密钥不得出现在 URL 中",
          400,
        );
      }
    }

    if (
      request.headers.get("Upgrade")?.toLowerCase() !== "websocket"
    ) {
      return httpError("upgrade_required", "需要 WebSocket upgrade", 426, {
        Upgrade: "websocket",
      });
    }

    const durableObjectId = env.ROOMS.idFromName(room);
    try {
      return await env.ROOMS.get(durableObjectId).fetch(request);
    } catch {
      return httpError("relay_unavailable", "relay 暂时不可用", 500);
    }
  },
} satisfies ExportedHandler<Env>;
