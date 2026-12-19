import { DurableObject } from "cloudflare:workers";
import { randomToken, secureEqual, sha256Hex } from "./crypto";

const TICKET_TTL_MS = 30_000;
const MAX_MESSAGE_BYTES = 64 * 1024;
const MAX_BUFFERED_BYTES = 1024 * 1024;
const CONTROL_TAG = "host-control";
const TUNNEL_TAG = "tunnel";

type RelayedSession = {
  id: string;
  expiresAt: number;
  guest: boolean;
  peerHash: string | null;
};

type TunnelAttachment = {
  role: "client" | "host";
  sessionId: string;
};

export type SessionResult =
  | {
      ok: true;
      ticket: string;
      roomId?: string;
      expiresAt: number;
      role: "client" | "host";
      sessionId: string;
    }
  | { ok: false; status: number; error: string };

export type RelayResult =
  | { ok: true; [key: string]: unknown }
  | { ok: false; status: number; error: string };

export class ConnectRoom extends DurableObject<Env> {
  constructor(ctx: DurableObjectState, env: Env) {
    super(ctx, env);
    ctx.blockConcurrencyWhile(async () => {
      this.ctx.storage.sql.exec(`
        CREATE TABLE IF NOT EXISTS meta (
          key TEXT PRIMARY KEY,
          value TEXT NOT NULL
        );
        CREATE TABLE IF NOT EXISTS peers (
          fingerprint TEXT PRIMARY KEY,
          name TEXT NOT NULL,
          token_hash TEXT NOT NULL,
          paired_at INTEGER NOT NULL
        );
        CREATE TABLE IF NOT EXISTS sessions (
          id TEXT PRIMARY KEY,
          created_at INTEGER NOT NULL,
          expires_at INTEGER NOT NULL,
          guest INTEGER NOT NULL DEFAULT 0,
          peer_hash TEXT,
          host_ticket_issued INTEGER NOT NULL DEFAULT 0
        );
        CREATE TABLE IF NOT EXISTS tickets (
          hash TEXT PRIMARY KEY,
          session_id TEXT NOT NULL,
          role TEXT NOT NULL,
          expires_at INTEGER NOT NULL,
          used INTEGER NOT NULL DEFAULT 0
        );
        CREATE TABLE IF NOT EXISTS buffers (
          id INTEGER PRIMARY KEY AUTOINCREMENT,
          session_id TEXT NOT NULL,
          sender TEXT NOT NULL,
          data BLOB NOT NULL
        );
        CREATE INDEX IF NOT EXISTS tickets_session ON tickets(session_id);
        CREATE INDEX IF NOT EXISTS buffers_session ON buffers(session_id, id);
      `);
    });
  }

  async initRoom(hostToken: string): Promise<RelayResult> {
    if (!hostToken) {
      return { ok: false, status: 400, error: "host token is required" };
    }
    const existing = this.meta("host_token_hash");
    if (existing) {
      return { ok: true };
    }
    this.ctx.storage.sql.exec(
      "INSERT INTO meta (key, value) VALUES ('host_token_hash', ?)",
      await sha256Hex(hostToken),
    );
    return { ok: true };
  }

  async openGuest(hostToken: string | null, ttlSeconds: number): Promise<RelayResult> {
    if (!(await this.isHost(hostToken))) {
      return unauthorized();
    }
    if (!this.hasHostControl()) {
      return conflict("host is offline");
    }
    if (ttlSeconds <= 0) {
      this.deleteMeta("guest_until");
      this.setMeta("guest_open", "1");
      await this.scheduleCleanup();
      return { ok: true, expiresAt: 0 };
    }
    const expiresAt = Date.now() + ttlSeconds * 1000;
    this.setMeta("guest_until", String(expiresAt));
    this.deleteMeta("guest_open");
    await this.scheduleCleanup();
    return { ok: true, expiresAt };
  }

  async closeGuest(hostToken: string | null): Promise<RelayResult> {
    if (!(await this.isHost(hostToken))) {
      return unauthorized();
    }
    this.deleteMeta("guest_until");
    this.deleteMeta("guest_open");
    return { ok: true };
  }

  async createClientSession(clientToken: string | null): Promise<SessionResult> {
    if (!this.hasHostControl()) {
      return conflict("host is offline");
    }
    const now = Date.now();
    let guest = false;
    let peerHash: string | null = null;
    if (clientToken) {
      peerHash = await sha256Hex(clientToken);
      const peer = this.ctx.storage.sql
        .exec<{ token_hash: string }>("SELECT token_hash FROM peers WHERE token_hash = ?", peerHash)
        .toArray()[0];
      if (!peer || !secureEqual(peer.token_hash, peerHash)) {
        return unauthorized();
      }
    } else {
      if (!this.guestAdmissionOpen(now)) {
        return forbidden("guest window is closed");
      }
      guest = true;
    }

    const sessionId = crypto.randomUUID();
    const expiresAt = now + TICKET_TTL_MS;
    this.ctx.storage.sql.exec(
      `INSERT INTO sessions
        (id, created_at, expires_at, guest, peer_hash, host_ticket_issued)
       VALUES (?, ?, ?, ?, ?, 0)`,
      sessionId,
      now,
      expiresAt,
      guest ? 1 : 0,
      peerHash,
    );
    const ticket = await this.issueTicket(sessionId, "client", expiresAt);
    const control = this.ctx.getWebSockets(CONTROL_TAG)[0];
    if (!control) {
      this.deleteSession(sessionId);
      return conflict("host is offline");
    }
    try {
      control.send(JSON.stringify({ type: "open-session", sessionId }));
    } catch {
      this.deleteSession(sessionId);
      return conflict("host is offline");
    }
    await this.scheduleCleanup();
    return {
      ok: true,
      ticket,
      expiresAt,
      role: "client",
      sessionId,
    };
  }

  async createHostSession(hostToken: string | null, sessionId: string): Promise<SessionResult> {
    if (!(await this.isHost(hostToken))) {
      return unauthorized();
    }
    const now = Date.now();
    const session = this.ctx.storage.sql
      .exec<{
        id: string;
        expires_at: number;
        guest: number;
        peer_hash: string | null;
        host_ticket_issued: number;
      }>("SELECT * FROM sessions WHERE id = ?", sessionId)
      .toArray()[0];
    if (!session || session.expires_at <= now) {
      return { ok: false, status: 404, error: "session not found" };
    }
    if (session.host_ticket_issued) {
      return conflict("host session ticket already issued");
    }
    this.ctx.storage.sql.exec(
      "UPDATE sessions SET host_ticket_issued = 1 WHERE id = ?",
      sessionId,
    );
    const ticket = await this.issueTicket(session.id, "host", session.expires_at);
    await this.scheduleCleanup();
    return {
      ok: true,
      ticket,
      expiresAt: session.expires_at,
      role: "host",
      sessionId: session.id,
    };
  }

  async registerPeer(
    hostToken: string | null,
    fingerprint: string,
    name: string,
    tokenHash: string,
  ): Promise<RelayResult> {
    if (!(await this.isHost(hostToken))) {
      return unauthorized();
    }
    if (!/^[0-9a-f]{64}$/.test(fingerprint) || !/^[0-9a-f]{64}$/.test(tokenHash)) {
      return { ok: false, status: 400, error: "invalid peer credentials" };
    }
    const cleanName = name || `peer-${fingerprint.slice(0, 8)}`;
    this.ctx.storage.sql.exec(
      `INSERT INTO peers (fingerprint, name, token_hash, paired_at)
       VALUES (?, ?, ?, ?)
       ON CONFLICT(fingerprint) DO UPDATE SET
         name = excluded.name,
         token_hash = excluded.token_hash,
         paired_at = excluded.paired_at`,
      fingerprint,
      cleanName,
      tokenHash,
      Date.now(),
    );
    return { ok: true };
  }

  async revokePeer(hostToken: string | null, fingerprint: string): Promise<RelayResult> {
    if (!(await this.isHost(hostToken))) {
      return unauthorized();
    }
    this.ctx.storage.sql.exec("DELETE FROM peers WHERE fingerprint = ?", fingerprint);
    return { ok: true };
  }

  async publicInfo(): Promise<{ exists: boolean; hostOnline: boolean }> {
    return {
      exists: Boolean(this.meta("host_token_hash")),
      hostOnline: this.hasHostControl(),
    };
  }

  async debugInfo(): Promise<{
    exists: boolean;
    hostOnline: boolean;
    guestOpen: boolean;
    guestUntil: number;
    peerCount: number;
    sessionCount: number;
    socketCount: number;
  }> {
    const peers = this.scalar("SELECT COUNT(*) AS count FROM peers");
    const sessions = this.scalar("SELECT COUNT(*) AS count FROM sessions");
    return {
      exists: Boolean(this.meta("host_token_hash")),
      hostOnline: this.hasHostControl(),
      guestOpen: this.guestOpen(),
      guestUntil: this.guestUntil(),
      peerCount: peers,
      sessionCount: sessions,
      socketCount: this.ctx.getWebSockets().length,
    };
  }

  override async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    if (request.headers.get("Upgrade")?.toLowerCase() !== "websocket") {
      return new Response("websocket upgrade required", { status: 426 });
    }
    if (url.pathname.endsWith("/control")) {
      return this.acceptControl(request);
    }
    if (url.pathname.endsWith("/tunnel")) {
      return this.acceptTunnel(request);
    }
    return new Response("not found", { status: 404 });
  }

  private async acceptControl(request: Request): Promise<Response> {
    if (!(await this.isHost(bearer(request)))) {
      return new Response("unauthorized", { status: 401 });
    }
    for (const old of this.ctx.getWebSockets(CONTROL_TAG)) {
      safeClose(old, 1000, "replaced by a new host control connection");
    }
    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);
    this.ctx.acceptWebSocket(server, [CONTROL_TAG]);
    return new Response(null, { status: 101, webSocket: client });
  }

  private async acceptTunnel(request: Request): Promise<Response> {
    const ticket = bearer(request);
    if (!ticket) {
      return new Response("unauthorized", { status: 401 });
    }
    const ticketHash = await sha256Hex(ticket);
    const row = this.ctx.storage.sql
      .exec<{
        hash: string;
        session_id: string;
        role: "client" | "host";
        expires_at: number;
        used: number;
      }>("SELECT * FROM tickets WHERE hash = ?", ticketHash)
      .toArray()[0];
    if (!row || row.used || row.expires_at <= Date.now()) {
      return new Response("invalid or expired ticket", { status: 401 });
    }
    this.ctx.storage.sql.exec("UPDATE tickets SET used = 1 WHERE hash = ?", ticketHash);

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);
    const attachment: TunnelAttachment = {
      role: row.role,
      sessionId: row.session_id,
    };
    this.ctx.acceptWebSocket(server, [TUNNEL_TAG, sessionTag(row.session_id), roleTag(row.role)]);
    server.serializeAttachment(attachment);
    await this.flushBuffered(server, row.session_id, row.role);
    return new Response(null, { status: 101, webSocket: client });
  }

  override async webSocketMessage(ws: WebSocket, message: string | ArrayBuffer): Promise<void> {
    const attachment = tunnelAttachment(ws);
    if (!attachment) {
      safeClose(ws, 1008, "control connections may not send data");
      return;
    }
    if (typeof message === "string") {
      safeClose(ws, 1003, "binary frames only");
      return;
    }
    const data = message instanceof ArrayBuffer ? message : new Uint8Array(message).buffer;
    if (data.byteLength > MAX_MESSAGE_BYTES) {
      safeClose(ws, 1009, "frame too large");
      return;
    }
    const peer = this.findPeer(attachment.sessionId, attachment.role);
    if (peer) {
      try {
        peer.send(data);
      } catch {
        safeClose(ws, 1011, "peer write failed");
      }
      return;
    }
    if (this.bufferedBytes(attachment.sessionId) + data.byteLength > MAX_BUFFERED_BYTES) {
      safeClose(ws, 1013, "peer not connected");
      return;
    }
    this.ctx.storage.sql.exec(
      "INSERT INTO buffers (session_id, sender, data) VALUES (?, ?, ?)",
      attachment.sessionId,
      attachment.role,
      new Uint8Array(data),
    );
  }

  override async webSocketClose(
    ws: WebSocket,
    code: number,
    reason: string,
    _wasClean: boolean,
  ): Promise<void> {
    const attachment = tunnelAttachment(ws);
    if (!attachment) {
      return;
    }
    const peer = this.findPeer(attachment.sessionId, attachment.role);
    if (peer) {
      safeClose(peer, code || 1000, reason);
    }
    this.deleteSession(attachment.sessionId);
  }

  override async webSocketError(ws: WebSocket, _error: unknown): Promise<void> {
    const attachment = tunnelAttachment(ws);
    if (!attachment) {
      return;
    }
    const peer = this.findPeer(attachment.sessionId, attachment.role);
    if (peer) {
      safeClose(peer, 1011, "tunnel peer failed");
    }
    this.deleteSession(attachment.sessionId);
  }

  override async alarm(): Promise<void> {
    const now = Date.now();
    if (this.guestUntil() <= now) {
      this.deleteMeta("guest_until");
    }
    const expired = this.ctx.storage.sql
      .exec<{ id: string }>("SELECT id FROM sessions WHERE expires_at <= ?", now)
      .toArray();
    for (const session of expired) {
      this.deleteSession(session.id);
    }
    this.ctx.storage.sql.exec("DELETE FROM tickets WHERE expires_at <= ?", now);
    await this.scheduleCleanup();
  }

  private async flushBuffered(ws: WebSocket, sessionId: string, role: "client" | "host"): Promise<void> {
    const pending = this.ctx.storage.sql
      .exec<{ id: number; data: ArrayBuffer }>(
        "SELECT id, data FROM buffers WHERE session_id = ? AND sender <> ? ORDER BY id",
        sessionId,
        role,
      )
      .toArray();
    for (const frame of pending) {
      const data = toArrayBuffer(frame.data);
      try {
        ws.send(data);
      } catch {
        break;
      }
      this.ctx.storage.sql.exec("DELETE FROM buffers WHERE id = ?", frame.id);
    }
  }

  private findPeer(sessionId: string, role: "client" | "host"): WebSocket | null {
    for (const ws of this.ctx.getWebSockets(sessionTag(sessionId))) {
      const attachment = tunnelAttachment(ws);
      if (attachment && attachment.sessionId === sessionId && attachment.role !== role) {
        return ws;
      }
    }
    return null;
  }

  private hasHostControl(): boolean {
    return this.ctx.getWebSockets(CONTROL_TAG).length > 0;
  }

  private async isHost(token: string | null): Promise<boolean> {
    const stored = this.meta("host_token_hash");
    if (!stored || !token) {
      return false;
    }
    return secureEqual(stored, await sha256Hex(token));
  }

  private async issueTicket(
    sessionId: string,
    role: "client" | "host",
    expiresAt: number,
  ): Promise<string> {
    const ticket = randomToken(32);
    const hash = await sha256Hex(ticket);
    this.ctx.storage.sql.exec(
      "INSERT INTO tickets (hash, session_id, role, expires_at, used) VALUES (?, ?, ?, ?, 0)",
      hash,
      sessionId,
      role,
      expiresAt,
    );
    return ticket;
  }

  private guestOpen(): boolean {
    return this.meta("guest_open") === "1";
  }

  private guestAdmissionOpen(now: number): boolean {
    return this.guestOpen() || this.guestUntil() > now;
  }

  private guestUntil(): number {
    return Number(this.meta("guest_until") ?? 0);
  }

  private bufferedBytes(sessionId: string): number {
    const row = this.ctx.storage.sql
      .exec<{ bytes: number | null }>(
        "SELECT SUM(length(data)) AS bytes FROM buffers WHERE session_id = ?",
        sessionId,
      )
      .toArray()[0];
    return Number(row?.bytes ?? 0);
  }

  private deleteSession(sessionId: string): void {
    this.ctx.storage.sql.exec("DELETE FROM sessions WHERE id = ?", sessionId);
    this.ctx.storage.sql.exec("DELETE FROM tickets WHERE session_id = ?", sessionId);
    this.ctx.storage.sql.exec("DELETE FROM buffers WHERE session_id = ?", sessionId);
  }

  private async scheduleCleanup(): Promise<void> {
    const now = Date.now();
    const candidates: number[] = [];
    const guest = this.guestUntil();
    if (guest > now) {
      candidates.push(guest);
    }
    const sessionExpiry = this.ctx.storage.sql
      .exec<{ expires_at: number | null }>(
        "SELECT MIN(expires_at) AS expires_at FROM sessions WHERE expires_at > ?",
        now,
      )
      .toArray()[0]?.expires_at;
    if (sessionExpiry) {
      candidates.push(Number(sessionExpiry));
    }
    const ticketExpiry = this.ctx.storage.sql
      .exec<{ expires_at: number | null }>(
        "SELECT MIN(expires_at) AS expires_at FROM tickets WHERE expires_at > ?",
        now,
      )
      .toArray()[0]?.expires_at;
    if (ticketExpiry) {
      candidates.push(Number(ticketExpiry));
    }
    if (candidates.length === 0) {
      await this.ctx.storage.deleteAlarm();
      return;
    }
    await this.ctx.storage.setAlarm(Math.min(...candidates));
  }

  private meta(key: string): string | null {
    return (
      this.ctx.storage.sql
        .exec<{ value: string }>("SELECT value FROM meta WHERE key = ?", key)
        .toArray()[0]?.value ?? null
    );
  }

  private setMeta(key: string, value: string): void {
    this.ctx.storage.sql.exec(
      "INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
      key,
      value,
    );
  }

  private deleteMeta(key: string): void {
    this.ctx.storage.sql.exec("DELETE FROM meta WHERE key = ?", key);
  }

  private scalar(query: string): number {
    const row = this.ctx.storage.sql.exec<{ count: number }>(query).toArray()[0];
    return Number(row?.count ?? 0);
  }
}

function tunnelAttachment(ws: WebSocket): TunnelAttachment | null {
  const value = ws.deserializeAttachment() as Partial<TunnelAttachment> | null;
  if (!value || (value.role !== "client" && value.role !== "host") || typeof value.sessionId !== "string") {
    return null;
  }
  return { role: value.role, sessionId: value.sessionId };
}

function sessionTag(sessionId: string): string {
  return `session:${sessionId}`;
}

function roleTag(role: "client" | "host"): string {
  return `role:${role}`;
}

function toArrayBuffer(data: ArrayBuffer | Uint8Array): ArrayBuffer {
  if (data instanceof ArrayBuffer) {
    return data;
  }
  return data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength) as ArrayBuffer;
}

function safeClose(ws: WebSocket, code: number, reason: string): void {
  try {
    ws.close(code, reason);
  } catch {
    // Already closed by the peer.
  }
}

function bearer(request: Request): string | null {
  const value = String(request.headers.get("Authorization") ?? "");
  if (!value.startsWith("Bearer ")) {
    return null;
  }
  return value.slice("Bearer ".length).trim() || null;
}

function unauthorized(): { ok: false; status: number; error: string } {
  return { ok: false, status: 401, error: "unauthorized" };
}

function forbidden(error: string): { ok: false; status: number; error: string } {
  return { ok: false, status: 403, error };
}

function conflict(error: string): { ok: false; status: number; error: string } {
  return { ok: false, status: 409, error };
}
