// Bench-only transport shim. Forward real WebSocket payloads to one known
// loopback Worker. Shape each direction independently; preserve FIFO order.
const profiles = {
  normal: { latencyMs: 0, bytesPerSecond: Infinity },
  weak: { latencyMs: 60, bytesPerSecond: 512 * 1024 },
};

export async function startLinkProfile(ws, target, profile) {
  if (!Object.hasOwn(profiles, profile)) throw Error("Unknown link profile");
  const shape = profiles[profile];
  if (profile === "normal") return { url: target, close: async () => {} };
  if (target.hostname !== "127.0.0.1" || target.protocol !== "ws:") {
    throw Error("The test proxy only forwards to a local Worker");
  }

  const { WebSocket, WebSocketServer } = ws;
  const server = new WebSocketServer({ host: "127.0.0.1", port: 0 });
  const active = new Set();
  await new Promise((done, fail) => {
    server.once("listening", done);
    server.once("error", fail);
  });

  server.on("connection", (down, request) => {
    const origin = new URL(request.url, "http://127.0.0.1");
    const targetURL = new URL(target);
    targetURL.search = origin.search;
    const up = new WebSocket(targetURL);
    const timers = new Set();
    let closed = false;
    const stop = () => {
      if (closed) return;
      closed = true;
      for (const timer of timers) clearTimeout(timer);
      timers.clear();
      active.delete(stop);
      if (up.readyState !== WebSocket.CLOSED) up.terminate();
      if (down.readyState !== WebSocket.CLOSED) down.terminate();
    };
    active.add(stop);
    let finalDownstreamDelivery = 0;
    function pipe(sender, receiver) {
      let nextSendAt = 0;
      sender.on("message", (data, binary) => {
        const now = performance.now();
        const bytes = Array.isArray(data)
          ? data.reduce((sum, item) => sum + item.byteLength, 0)
          : data.byteLength;
        nextSendAt = Math.max(now, nextSendAt) + 1_000 * bytes / shape.bytesPerSecond;
        const delivery = nextSendAt + shape.latencyMs;
        if (receiver === down) finalDownstreamDelivery = delivery;
        const timer = setTimeout(() => {
          timers.delete(timer);
          if (receiver.readyState === WebSocket.OPEN) receiver.send(data, { binary });
          else if (receiver.readyState === WebSocket.CONNECTING) {
            receiver.once("open", () => {
              if (!closed) receiver.send(data, { binary });
            });
          }
        }, Math.ceil(delivery - now));
        timers.add(timer);
      });
      sender.on("error", stop);
    }
    pipe(down, up);
    pipe(up, down);
    down.on("close", stop);
    up.on("close", () => {
      if (closed) return;
      // A real link delivers already-sent application data before its close.
      // In particular the relay may send a human-facing error then close.
      const timer = setTimeout(() => {
        timers.delete(timer);
        if (down.readyState === WebSocket.OPEN) down.close();
        else stop();
      }, Math.max(0, Math.ceil(finalDownstreamDelivery - performance.now()) + 2));
      timers.add(timer);
    });
  });
  const url = new URL("/ws", "ws://127.0.0.1:" + server.address().port);
  return {
    url,
    close: async () => {
      for (const stop of active) stop();
      await new Promise((done, fail) => server.close((error) => error ? fail(error) : done()));
    },
  };
}
