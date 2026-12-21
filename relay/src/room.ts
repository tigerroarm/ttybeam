import { DurableObject } from "cloudflare:workers";
import {
  DIRECTED_HEADER_BYTES,
  errorMessage,
  FRAME_DIRECTED_TO_VIEWER,
  FRAME_HOST_TO_VIEWERS,
  FRAME_VIEWER_TO_HOST,
  HELLO_TIMEOUT_MS,
  HOST_GRACE_MS,
  INPUT_HEADER_BYTES,
  isRoomId,
  isViewerId,
  MAX_FRAME_BYTES,
  MAX_TTL_SECONDS,
  MAX_VIEWERS,
  MIN_ENCRYPTED_TRAILER_BYTES,
  OUTPUT_HEADER_BYTES,
  parseHello,
  PROTOCOL_VERSION,
  randomViewerId,
  VIEWER_ID_ENCODED_BYTES,
  type ErrorMessage,
  type HostMessage,
  type PeerMessage,
  type ReadyMessage,
  timingSafeEqualHex,
} from "./protocol";

const ROOM_STORAGE_KEY = "room";

interface StoredRoom {
  room: string;
  auth: string;
  resumeAuth?: string;
  ttlSeconds: number;
  createdAt?: number;
  expiresAt: number;
  hostGraceUntil?: number;
}

interface PendingAttachment {
  role: "pending";
  room: string;
  helloDeadline: number;
  departed?: boolean;
}

interface JoinedAttachment {
  role: "host" | "viewer";
  room: string;
  name: string;
  expiresAt: number;
  viewerId?: string;
  departed?: boolean;
}

type SocketAttachment = PendingAttachment | JoinedAttachment;

export class Room extends DurableObject<Env> {
  override async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    const roomValues = url.searchParams.getAll("room");
    const room = roomValues[0];

    if (
      request.method !== "GET" ||
      request.headers.get("Upgrade")?.toLowerCase() !== "websocket" ||
      roomValues.length !== 1 ||
      room === undefined ||
      !isRoomId(room)
    ) {
      return new Response(
        JSON.stringify(errorMessage("invalid_room", "非法的 relay 请求")),
        {
          status: 400,
          headers: {
            "Cache-Control": "no-store",
            "Content-Type": "application/json; charset=utf-8",
          },
        },
      );
    }

    for (const key of url.searchParams.keys()) {
      if (key !== "room") {
        return new Response(
          JSON.stringify(errorMessage("invalid_query", "仅允许 room 查询参数，密钥不得出现在 URL 中")),
          {
            status: 400,
            headers: {
              "Cache-Control": "no-store",
              "Content-Type": "application/json; charset=utf-8",
            },
          },
        );
      }
    }

    const pair = new WebSocketPair();
    const client = pair[0];
    const server = pair[1];
    const now = Date.now();

    this.ctx.acceptWebSocket(server);
    const helloDeadline = now + HELLO_TIMEOUT_MS;
    this.writeAttachment(server, {
      role: "pending",
      room,
      helloDeadline,
    });
    await this.scheduleAlarm(helloDeadline);

    return new Response(null, { status: 101, webSocket: client });
  }

  override async webSocketMessage(
    ws: WebSocket,
    message: ArrayBuffer | string,
  ): Promise<void> {
    const attachment = this.readAttachment(ws);
    if (attachment === null || attachment.departed === true) {
      return;
    }

    if (attachment.role === "pending") {
      if (typeof message !== "string") {
        await this.reject(
          ws,
          attachment,
          "hello_required",
          "连接后 5 秒内先发送 JSON hello",
          1008,
        );
        return;
      }
      if (Date.now() > attachment.helloDeadline) {
        await this.reject(
          ws,
          attachment,
          "hello_timeout",
          "5 秒内未收到 hello",
          1008,
        );
        return;
      }
      await this.handleHello(ws, attachment, message);
      return;
    }

    if (Date.now() >= attachment.expiresAt) {
      await this.closeRoom("room_expired", "房间已过期");
      return;
    }
    if (typeof message === "string") {
      if (attachment.role === "host" && (await this.handleHostControl(ws, message))) {
        return;
      }
      await this.reject(
        ws,
        attachment,
        "binary_required",
        "hello 后只接受二进制密文帧",
        1003,
      );
      return;
    }
    if (message.byteLength > MAX_FRAME_BYTES) {
      await this.reject(
        ws,
        attachment,
        "frame_too_large",
        "单帧最大 128 KiB",
        1009,
      );
      return;
    }
    if (message.byteLength < 1) {
      await this.reject(
        ws,
        attachment,
        "invalid_frame",
        "空二进制帧",
        1008,
      );
      return;
    }

    const frameType = new Uint8Array(message, 0, 1)[0];
    if (attachment.role === "host") {
      if (frameType === FRAME_HOST_TO_VIEWERS) {
        if (message.byteLength < OUTPUT_HEADER_BYTES + MIN_ENCRYPTED_TRAILER_BYTES) {
          await this.reject(
            ws,
            attachment,
            "invalid_frame",
            "0x01 输出帧头或密文长度无效",
            1008,
          );
          return;
        }
        this.forwardToViewers(message);
        return;
      }

      if (frameType === FRAME_DIRECTED_TO_VIEWER) {
        if (message.byteLength < DIRECTED_HEADER_BYTES + MIN_ENCRYPTED_TRAILER_BYTES) {
          await this.reject(
            ws,
            attachment,
            "invalid_frame",
            "0x03 定向输出帧头或密文长度无效",
            1008,
          );
          return;
        }
        const targetViewerId = this.readFrameViewerId(message, 1);
        if (targetViewerId === null) {
          await this.reject(
            ws,
            attachment,
            "invalid_frame",
            "0x03 定向输出缺少有效 target viewer_id",
            1008,
          );
          return;
        }
        this.forwardToViewer(targetViewerId, message);
        return;
      }

      {
        await this.reject(
          ws,
          attachment,
          "invalid_frame",
          "host 只能发送 0x01 广播或 0x03 定向输出帧",
          1008,
        );
        return;
      }
    }

    if (frameType !== FRAME_VIEWER_TO_HOST) {
      await this.reject(
        ws,
        attachment,
        "invalid_frame",
        "viewer 只能发送 0x02 帧",
        1008,
      );
      return;
    }
    if (message.byteLength < INPUT_HEADER_BYTES + MIN_ENCRYPTED_TRAILER_BYTES) {
      await this.reject(
        ws,
        attachment,
        "invalid_frame",
        "0x02 输入帧头或密文长度无效",
        1008,
      );
      return;
    }
    const senderViewerId = this.readFrameViewerId(message, 1);
    if (
      senderViewerId === null ||
      attachment.viewerId === undefined ||
      senderViewerId !== attachment.viewerId
    ) {
      await this.reject(
        ws,
        attachment,
        "invalid_frame",
        "0x02 输入帧的 viewer_id 与当前连接不匹配",
        1008,
      );
      return;
    }
    const host = this.findHost();
    if (host === null) {
      if (await this.hostGraceActive()) {
        return;
      }
      await this.closeRoom("room_closed", "主机已断开");
      return;
    }
    this.safeSend(host, message);
  }

  override async webSocketClose(
    ws: WebSocket,
    code: number,
    _reason: string,
    _wasClean: boolean,
  ): Promise<void> {
    const attachment = this.readAttachment(ws);
    if (attachment === null || attachment.departed === true) {
      this.acknowledgeClose(ws, code);
      return;
    }

    this.markDeparted(ws, attachment);
    if (attachment.role === "host") {
      if (code === 1000 || code === 1001) {
        await this.closeRoom("room_closed", "主机已断开", ws);
      } else {
        await this.holdHostAway();
      }
    } else if (attachment.role === "viewer") {
      this.broadcastPeer(attachment.name, "leave", ws, attachment.viewerId);
    } else {
      await this.scheduleAlarm();
    }
    this.acknowledgeClose(ws, code);
  }

  override async webSocketError(
    ws: WebSocket,
    _error: unknown,
  ): Promise<void> {
    const attachment = this.readAttachment(ws);
    if (attachment === null || attachment.departed === true) {
      return;
    }

    this.markDeparted(ws, attachment);
    if (attachment.role === "host") {
      await this.holdHostAway();
    } else if (attachment.role === "viewer") {
      this.broadcastPeer(attachment.name, "leave", ws, attachment.viewerId);
    } else {
      await this.scheduleAlarm();
    }
    this.safeClose(ws, 1011, "socket_error");
  }

  override async alarm(): Promise<void> {
    const now = Date.now();
    const room = await this.loadRoom();

    if (room !== null && room.expiresAt <= now) {
      await this.closeRoom("room_expired", "房间已到期");
      return;
    }
    if (
      room !== null &&
      room.hostGraceUntil !== undefined &&
      room.hostGraceUntil <= now &&
      this.findHost() === null
    ) {
      await this.closeRoom("room_closed", "主机已断开");
      return;
    }

    for (const socket of this.ctx.getWebSockets()) {
      const attachment = this.readAttachment(socket);
      if (
        attachment?.role === "pending" &&
        attachment.departed !== true &&
        attachment.helloDeadline <= now
      ) {
        this.markDeparted(socket, attachment);
        this.sendJson(
          socket,
          errorMessage("hello_timeout", "5 秒内未收到 hello"),
        );
        this.safeClose(socket, 1008, "hello_timeout");
      }
    }

    await this.scheduleAlarm();
  }

  private async handleHello(
    ws: WebSocket,
    pending: PendingAttachment,
    raw: string,
  ): Promise<void> {
    const hello = parseHello(raw);
    if (!hello.ok) {
      await this.reject(ws, pending, hello.code, hello.message, 1008);
      return;
    }

    const room = await this.loadRoom();
    if (hello.role === "host") {
      if (room !== null && room.expiresAt <= Date.now()) {
        await this.closeRoom("room_expired", "房间已过期", ws);
        if (hello.resumeOnly) {
          await this.reject(
            ws,
            pending,
            "room_not_found",
            "房间不存在或已过期",
            1008,
          );
          return;
        }
      }

      const activeHost = this.findHost();
      const currentRoom = await this.loadRoom();
      if (activeHost !== null) {
        await this.reject(
          ws,
          pending,
          "host_exists",
          "房间已存在，不能重复创建 host",
          1008,
        );
        return;
      }
      if (currentRoom !== null && currentRoom.expiresAt > Date.now()) {
        if (
          !timingSafeEqualHex(hello.auth, currentRoom.auth) ||
          currentRoom.resumeAuth === undefined ||
          hello.resume === undefined ||
          !timingSafeEqualHex(hello.resume, currentRoom.resumeAuth)
        ) {
          await this.reject(
            ws,
            pending,
            "auth_failed",
            "auth 校验失败",
            1008,
          );
          return;
        }
        const resumedRoom: StoredRoom = {
          room: currentRoom.room,
          auth: currentRoom.auth,
          resumeAuth: currentRoom.resumeAuth,
          ttlSeconds: currentRoom.ttlSeconds,
          expiresAt: currentRoom.expiresAt,
        };
        await this.ctx.storage.put(ROOM_STORAGE_KEY, resumedRoom);
        this.writeAttachment(ws, {
          role: "host",
          room: resumedRoom.room,
          name: hello.name,
          expiresAt: resumedRoom.expiresAt,
        });
        this.sendReady(ws, "host", resumedRoom.room);
        this.broadcastHost("back");
        for (const viewer of this.findViewers()) {
          const viewerAttachment = this.readAttachment(viewer);
          if (
            viewerAttachment?.role === "viewer" &&
            viewerAttachment.viewerId !== undefined
          ) {
            this.sendPeer(
              ws,
              "join",
              viewerAttachment.name,
              viewerAttachment.viewerId,
            );
          }
        }
        await this.scheduleAlarm();
        return;
      }

      if (hello.resumeOnly) {
        await this.reject(
          ws,
          pending,
          "room_not_found",
          "房间不存在或已过期",
          1008,
        );
        return;
      }

      if (currentRoom === null || currentRoom.expiresAt <= Date.now()) {
        this.closeOtherJoinedSockets(ws);
      }

      const createdRoom: StoredRoom = {
        room: pending.room,
        auth: hello.auth,
        ...(hello.resume === undefined ? {} : { resumeAuth: hello.resume }),
        ttlSeconds: hello.ttlSeconds,
        createdAt: Date.now(),
        expiresAt: Date.now() + hello.ttlSeconds * 1_000,
      };
      await this.ctx.storage.put(ROOM_STORAGE_KEY, createdRoom);
      this.writeAttachment(ws, {
        role: "host",
        room: createdRoom.room,
        name: hello.name,
        expiresAt: createdRoom.expiresAt,
      });
      this.sendReady(ws, "host", createdRoom.room);
      await this.scheduleAlarm();
      return;
    }

    if (room === null) {
      await this.reject(
        ws,
        pending,
        "room_not_found",
        "房间不存在或已过期",
        1008,
      );
      return;
    }
    if (room.expiresAt <= Date.now()) {
      await this.closeRoom("room_expired", "房间已过期");
      return;
    }
    if (!timingSafeEqualHex(hello.auth, room.auth)) {
      await this.reject(
        ws,
        pending,
        "auth_failed",
        "auth 校验失败",
        1008,
      );
      return;
    }

    const host = this.findHost();
    if (host === null && !(await this.hostGraceActive())) {
      await this.closeRoom("room_closed", "主机已断开");
      return;
    }

    const existingViewers = this.findViewers();
    if (existingViewers.length >= MAX_VIEWERS) {
      await this.reject(
        ws,
        pending,
        "room_full",
        `房间已满，最多 ${MAX_VIEWERS} 个 viewer`,
        1008,
      );
      return;
    }

    const viewersBeforeJoin = [
      ...(host === null ? [] : [this.readAttachment(host)]),
      ...existingViewers.map((viewer) => this.readAttachment(viewer)),
    ].filter(
      (attachment): attachment is JoinedAttachment =>
        attachment !== null &&
        attachment.departed !== true &&
        attachment.role !== "pending",
    );

    const viewerId = this.uniqueViewerId(existingViewers);
    this.writeAttachment(ws, {
      role: "viewer",
      room: room.room,
      name: hello.name,
      expiresAt: room.expiresAt,
      viewerId,
    });

    this.sendReady(ws, "viewer", room.room, viewerId);
    if (host === null && (await this.hostGraceActive())) {
      const away: HostMessage = { v: PROTOCOL_VERSION, t: "host", event: "away" };
      this.sendJson(ws, away);
    }
    for (const peer of viewersBeforeJoin) {
      this.sendPeer(ws, "join", peer.name, peer.viewerId);
    }
    for (const peerSocket of [...(host === null ? [] : [host]), ...existingViewers]) {
      this.sendPeer(peerSocket, "join", hello.name, viewerId);
    }
  }

  private uniqueViewerId(activeViewers: WebSocket[]): string {
    const activeIds = new Set<string>();
    for (const viewer of activeViewers) {
      const attachment = this.readAttachment(viewer);
      if (attachment?.role === "viewer" && attachment.viewerId !== undefined) {
        activeIds.add(attachment.viewerId);
      }
    }

    for (;;) {
      const viewerId = randomViewerId();
      if (!activeIds.has(viewerId) && this.findViewer(viewerId) === null) {
        return viewerId;
      }
    }
  }

  private forwardToViewers(frame: ArrayBuffer): void {
    for (const viewer of this.findViewers()) {
      this.safeSend(viewer, frame);
    }
  }

  private forwardToViewer(viewerId: string, frame: ArrayBuffer): void {
    const viewer = this.findViewer(viewerId);
    if (viewer !== null) {
      this.safeSend(viewer, frame);
    }
  }

  private readFrameViewerId(frame: ArrayBuffer, offset: number): string | null {
    if (frame.byteLength < offset + VIEWER_ID_ENCODED_BYTES) {
      return null;
    }
    let viewerId = "";
    const bytes = new Uint8Array(
      frame,
      offset,
      VIEWER_ID_ENCODED_BYTES,
    );
    for (const byte of bytes) {
      if (byte < 0x21 || byte > 0x7e) {
        return null;
      }
      viewerId += String.fromCharCode(byte);
    }
    return isViewerId(viewerId) ? viewerId : null;
  }

  private findHost(): WebSocket | null {
    for (const socket of this.ctx.getWebSockets()) {
      const attachment = this.readAttachment(socket);
      if (
        attachment?.role === "host" &&
        attachment.departed !== true
      ) {
        return socket;
      }
    }
    return null;
  }

  private findViewers(): WebSocket[] {
    const viewers: WebSocket[] = [];
    for (const socket of this.ctx.getWebSockets()) {
      const attachment = this.readAttachment(socket);
      if (
        attachment?.role === "viewer" &&
        attachment.departed !== true
      ) {
        viewers.push(socket);
      }
    }
    return viewers;
  }

  private findViewer(viewerId: string): WebSocket | null {
    for (const socket of this.ctx.getWebSockets()) {
      const attachment = this.readAttachment(socket);
      if (
        attachment?.role === "viewer" &&
        attachment.departed !== true &&
        attachment.viewerId === viewerId
      ) {
        return socket;
      }
    }
    return null;
  }

  private broadcastPeer(
    name: string,
    event: "join" | "leave",
    except: WebSocket,
    viewerId: string | undefined,
  ): void {
    if (viewerId === undefined) {
      return;
    }
    for (const socket of this.ctx.getWebSockets()) {
      if (socket === except) {
        continue;
      }
      const attachment = this.readAttachment(socket);
      if (
        (attachment?.role === "host" || attachment?.role === "viewer") &&
        attachment.departed !== true
      ) {
        this.sendPeer(socket, event, name, viewerId);
      }
    }
  }

  private async closeRoom(
    code: string,
    message: string,
    except?: WebSocket,
  ): Promise<void> {
    const sockets = this.ctx.getWebSockets();
    const active = sockets
      .map((socket) => ({
        socket,
        attachment: this.readAttachment(socket),
      }))
      .filter(
        (
          entry,
        ): entry is { socket: WebSocket; attachment: SocketAttachment } =>
          entry.attachment !== null && entry.attachment.departed !== true,
      );

    for (const entry of active) {
      this.markDeparted(entry.socket, entry.attachment);
    }
    for (const entry of active) {
      if (entry.socket === except) {
        continue;
      }
      this.sendJson(entry.socket, errorMessage(code, message));
      this.safeClose(entry.socket, 1001, code);
    }

    await this.ctx.storage.delete(ROOM_STORAGE_KEY);
    await this.ctx.storage.deleteAlarm();
  }

  private closeOtherJoinedSockets(spare: WebSocket): void {
    for (const socket of this.ctx.getWebSockets()) {
      if (socket === spare) {
        continue;
      }
      const attachment = this.readAttachment(socket);
      if (
        (attachment?.role === "host" || attachment?.role === "viewer") &&
        attachment.departed !== true
      ) {
        this.markDeparted(socket, attachment);
        this.sendJson(
          socket,
          errorMessage("room_expired", "旧房间已过期"),
        );
        this.safeClose(socket, 1001, "room_expired");
      }
    }
  }

  private async reject(
    ws: WebSocket,
    attachment: SocketAttachment,
    code: string,
    message: string,
    closeCode: number,
  ): Promise<void> {
    this.markDeparted(ws, attachment);
    this.sendJson(ws, errorMessage(code, message));
    this.safeClose(ws, closeCode, code);
    if (attachment.role === "host") {
      await this.holdHostAway();
    } else {
      if (attachment.role === "viewer") {
        this.broadcastPeer(
          attachment.name,
          "leave",
          ws,
          attachment.viewerId,
        );
      }
      await this.scheduleAlarm();
    }
  }

  private sendReady(
    ws: WebSocket,
    role: "host" | "viewer",
    room: string,
    viewerId?: string,
  ): void {
    const ready: ReadyMessage = {
      v: PROTOCOL_VERSION,
      t: "ready",
      role,
      room,
      ...(viewerId === undefined ? {} : { viewer_id: viewerId }),
    };
    this.sendJson(ws, ready);
  }

  private sendPeer(
    ws: WebSocket,
    event: "join" | "leave",
    name: string,
    viewerId?: string,
  ): void {
    const peer: PeerMessage = {
      v: PROTOCOL_VERSION,
      t: "peer",
      event,
      name,
      ...(viewerId === undefined ? {} : { viewer_id: viewerId }),
    };
    this.sendJson(ws, peer);
  }

  private sendJson(
    ws: WebSocket,
    value: ReadyMessage | PeerMessage | ErrorMessage | HostMessage,
  ): void {
    this.safeSend(ws, JSON.stringify(value));
  }

  private safeSend(ws: WebSocket, value: ArrayBuffer | string): void {
    try {
      ws.send(value);
    } catch {}
  }

  private safeClose(ws: WebSocket, code: number, reason: string): void {
    try {
      ws.close(code, reason);
    } catch {
      try {
        ws.close();
      } catch {}
    }
  }

  private acknowledgeClose(ws: WebSocket, code: number): void {
    try {
      if (
        code >= 1000 &&
        code < 5000 &&
        ![1004, 1005, 1006, 1015].includes(code)
      ) {
        ws.close(code);
      } else {
        ws.close();
      }
    } catch {}
  }

  private readAttachment(ws: WebSocket): SocketAttachment | null {
    const value: unknown = ws.deserializeAttachment();
    if (typeof value !== "object" || value === null) {
      return null;
    }
    const record = value as Record<string, unknown>;
    if (
      record.role !== "pending" &&
      record.role !== "host" &&
      record.role !== "viewer"
    ) {
      return null;
    }
    return value as SocketAttachment;
  }

  private writeAttachment(ws: WebSocket, value: SocketAttachment): void {
    ws.serializeAttachment(value);
  }

  private markDeparted(
    ws: WebSocket,
    attachment: SocketAttachment,
  ): void {
    this.writeAttachment(ws, { ...attachment, departed: true });
  }

  private async loadRoom(): Promise<StoredRoom | null> {
    return (await this.ctx.storage.get<StoredRoom>(ROOM_STORAGE_KEY)) ?? null;
  }

  private roomCreatedAt(room: StoredRoom): number {
    if (typeof room.createdAt === "number" && room.createdAt > 0) {
      return room.createdAt;
    }
    return room.expiresAt - room.ttlSeconds * 1_000;
  }

  private async handleHostControl(ws: WebSocket, raw: string): Promise<boolean> {
    let parsed: unknown;
    try {
      parsed = JSON.parse(raw);
    } catch {
      return false;
    }
    if (!parsed || typeof parsed !== "object") {
      return false;
    }
    const message = parsed as { v?: unknown; t?: unknown; ttl?: unknown };
    if (message.v !== 1 || message.t !== "extend") {
      return false;
    }
    const requested = message.ttl;
    if (typeof requested !== "number" || !Number.isInteger(requested) || requested < 1) {
      ws.send(JSON.stringify(errorMessage("invalid_ttl", "ttl 必须是正整数，最大 7200 秒")));
      return true;
    }

    const room = await this.loadRoom();
    if (room === null || room.expiresAt <= Date.now()) {
      await this.closeRoom("room_expired", "房间已过期");
      return true;
    }

    const maxExpires = this.roomCreatedAt(room) + MAX_TTL_SECONDS * 1_000;
    const requestedExpires = Date.now() + Math.min(requested, MAX_TTL_SECONDS) * 1_000;
    const nextExpires = Math.min(Math.max(room.expiresAt, requestedExpires), maxExpires);
    room.createdAt = this.roomCreatedAt(room);
    room.expiresAt = nextExpires;
    room.ttlSeconds = Math.max(1, Math.ceil((nextExpires - room.createdAt) / 1_000));
    await this.ctx.storage.put(ROOM_STORAGE_KEY, room);

    for (const socket of this.ctx.getWebSockets()) {
      const joined = this.readAttachment(socket);
      if (joined !== null && (joined.role === "host" || joined.role === "viewer")) {
        this.writeAttachment(socket, { ...joined, expiresAt: nextExpires });
      }
    }
    await this.scheduleAlarm();
    const remaining = Math.max(1, Math.ceil((nextExpires - Date.now()) / 1_000));
    ws.send(JSON.stringify({ v: 1, t: "extended", ttl: remaining }));
    return true;
  }

  private hostGraceMs(): number {
    const configured = Number(
      (this.env as Env & { HOST_GRACE_MS?: string }).HOST_GRACE_MS,
    );
    if (Number.isFinite(configured) && configured >= 200 && configured <= 120_000) {
      return configured;
    }
    return HOST_GRACE_MS;
  }

  private async hostGraceActive(): Promise<boolean> {
    const room = await this.loadRoom();
    return (
      room !== null &&
      room.hostGraceUntil !== undefined &&
      room.hostGraceUntil > Date.now() &&
      room.expiresAt > Date.now()
    );
  }

  private async holdHostAway(): Promise<void> {
    const room = await this.loadRoom();
    if (room === null || room.expiresAt <= Date.now()) {
      await this.closeRoom("room_closed", "主机已断开");
      return;
    }
    room.hostGraceUntil = Math.min(
      Date.now() + this.hostGraceMs(),
      room.expiresAt,
    );
    await this.ctx.storage.put(ROOM_STORAGE_KEY, room);
    this.broadcastHost("away");
    await this.scheduleAlarm(room.hostGraceUntil);
  }

  private broadcastHost(event: "away" | "back"): void {
    for (const viewer of this.findViewers()) {
      const message: HostMessage = { v: PROTOCOL_VERSION, t: "host", event };
      this.sendJson(viewer, message);
    }
  }

  private async scheduleAlarm(extraDeadline?: number): Promise<void> {
    const now = Date.now();
    const room = await this.loadRoom();
    let nextAlarm: number | null =
      room !== null && room.expiresAt > now ? room.expiresAt : null;
    if (
      room?.hostGraceUntil !== undefined &&
      room.hostGraceUntil > now &&
      (nextAlarm === null || room.hostGraceUntil < nextAlarm)
    ) {
      nextAlarm = room.hostGraceUntil;
    }
    if (
      extraDeadline !== undefined &&
      extraDeadline > now &&
      (nextAlarm === null || extraDeadline < nextAlarm)
    ) {
      nextAlarm = extraDeadline;
    }

    for (const socket of this.ctx.getWebSockets()) {
      const attachment = this.readAttachment(socket);
      if (
        attachment?.role === "pending" &&
        attachment.departed !== true &&
        attachment.helloDeadline > now &&
        (nextAlarm === null || attachment.helloDeadline < nextAlarm)
      ) {
        nextAlarm = attachment.helloDeadline;
      }
    }

    const currentAlarm = await this.ctx.storage.getAlarm();
    if (nextAlarm === null) {
      if (currentAlarm !== null) {
        await this.ctx.storage.deleteAlarm();
      }
    } else if (nextAlarm !== currentAlarm) {
      await this.ctx.storage.setAlarm(nextAlarm);
    }
  }
}
