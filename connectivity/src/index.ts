import { ConnectRoom, type RelayResult } from "./room";
import { PAIR_TTL_MS, PairSession } from "./pair";
import { randomToken, secureEqual, sha256Hex } from "./crypto";

export { ConnectRoom, PairSession };

type RuntimeEnv = Env & {
  CONNECT_HOST_SECRET?: string;
};

const ROOM_ID = /^[A-Za-z0-9_-]{16,64}$/;
const FINGERPRINT = /^[0-9a-f]{64}$/;
const PAIR_PUBLIC_KEY = /^[A-Za-z0-9_-]{43}$/;
const PAIR_CIPHERTEXT = /^[A-Za-z0-9_-]{32,4096}$/;
const MAX_GUEST_TTL_SECONDS = 600;

export default {
  async fetch(request: Request, env: RuntimeEnv): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/healthz") {
      return Response.json({ ok: true });
    }
    if (url.pathname === "/v1/rooms") {
      if (request.method !== "POST") {
        return methodNotAllowed("POST");
      }
      return createRoom(request, env);
    }
    if (url.pathname === "/v1/pair-sessions") {
      if (request.method !== "POST") {
        return methodNotAllowed("POST");
      }
      return createPairSession(request, env);
    }
    const pairRoute = parsePairRoute(url.pathname);
    if (pairRoute) {
      return handlePairRoute(request, env, url, pairRoute.action, pairRoute.sessionId);
    }
    if (url.pathname.startsWith("/c/")) {
      return connectLanding(url, env);
    }

    const route = parseRoomRoute(url.pathname);
    if (!route) {
      return notFound();
    }
    if (!(await allowRequest(env, request, route.roomId))) {
      return jsonError(429, "rate limit exceeded");
    }
    const stub = env.ROOMS.getByName(route.roomId);

    if (route.action === "guest") {
      if (request.method !== "PUT" && request.method !== "DELETE") {
        return methodNotAllowed("PUT, DELETE");
      }
      const token = bearer(request);
      if (request.method === "DELETE") {
        const result = await stub.closeGuest(token);
        return relayResponse(result);
      }
      const body = await readJSON<{ ttlSeconds?: number }>(request);
      const requested = Number(body.ttlSeconds);
      const ttl =
        Number.isFinite(requested) && requested > 0
          ? Math.max(1, Math.min(MAX_GUEST_TTL_SECONDS, Math.trunc(requested)))
          : 0;
      const result = await stub.openGuest(token, ttl);
      return relayResponse(result);
    }

    if (route.action === "sessions") {
      if (request.method !== "POST") {
        return methodNotAllowed("POST");
      }
      const body = await readJSON<{ role?: string; sessionId?: string }>(request);
      if (body.role === "host") {
        if (!body.sessionId) {
          return jsonError(400, "sessionId is required");
        }
        const result = await stub.createHostSession(bearer(request), body.sessionId);
        return relayResponse(result);
      }
      if (body.role !== "client") {
        return jsonError(400, "role must be client or host");
      }
      const result = await stub.createClientSession(bearer(request));
      return relayResponse(result);
    }

    if (route.action === "control") {
      if (!isWebSocket(request)) {
        return new Response("websocket upgrade required", { status: 426 });
      }
      return stub.fetch(request);
    }

    if (route.action === "tunnel") {
      if (!isWebSocket(request)) {
        return new Response("websocket upgrade required", { status: 426 });
      }
      return stub.fetch(request);
    }

    if (route.action === "peers") {
      if (request.method !== "POST") {
        return methodNotAllowed("POST");
      }
      const body = await readJSON<{
        fingerprint?: string;
        name?: string;
        tokenHash?: string;
      }>(request);
      const fingerprint = String(body.fingerprint ?? "").toLowerCase();
      if (!FINGERPRINT.test(fingerprint)) {
        return jsonError(400, "invalid fingerprint");
      }
      const tokenHash = String(body.tokenHash ?? "").toLowerCase();
      if (!FINGERPRINT.test(tokenHash)) {
        return jsonError(400, "invalid token hash");
      }
      const result = await stub.registerPeer(
        bearer(request),
        fingerprint,
        String(body.name ?? "").trim(),
        tokenHash,
      );
      return relayResponse(result);
    }

    if (route.action === "peer") {
      if (request.method !== "DELETE") {
        return methodNotAllowed("DELETE");
      }
      if (!FINGERPRINT.test(route.fingerprint)) {
        return jsonError(400, "invalid fingerprint");
      }
      const result = await stub.revokePeer(bearer(request), route.fingerprint);
      return relayResponse(result);
    }

    return notFound();
  },
} satisfies ExportedHandler<RuntimeEnv>;

async function createRoom(request: Request, env: RuntimeEnv): Promise<Response> {
  if (!(await allowRequest(env, request, "create-room"))) {
    return jsonError(429, "rate limit exceeded");
  }
  if (!(await matchesDeploymentPassword(request, env))) {
    return jsonError(403, "invalid deployment password");
  }
  const roomId = randomToken(16);
  const hostToken = randomToken(32);
  const result = await env.ROOMS.getByName(roomId).initRoom(hostToken);
  if (!result.ok) {
    return relayResponse(result);
  }
  return Response.json({ roomId, hostToken });
}

async function createPairSession(request: Request, env: RuntimeEnv): Promise<Response> {
  if (!(await allowRequest(env, request, "create-pair"))) {
    return jsonError(429, "rate limit exceeded");
  }
  if (!(await matchesDeploymentPassword(request, env))) {
    return jsonError(403, "invalid deployment password");
  }
  const body = await readJSON<{ publicKey?: string }>(request);
  const publicKey = String(body.publicKey ?? "");
  if (!PAIR_PUBLIC_KEY.test(publicKey)) {
    return jsonError(400, "invalid public key");
  }
  const sessionId = randomToken(16);
  const claimToken = randomToken(32);
  const expiresAt = Date.now() + PAIR_TTL_MS;
  const result = await env.PAIR_SESSIONS.getByName(sessionId).init(
    await sha256Hex(claimToken),
    publicKey,
    expiresAt,
  );
  if (!result.ok) {
    return relayResponse(result);
  }
  return Response.json({ sessionId, claimToken, expiresAt });
}

async function handlePairRoute(
  request: Request,
  env: RuntimeEnv,
  url: URL,
  action: "status" | "claim",
  sessionId: string,
): Promise<Response> {
  const expectedMethod = action === "status" ? "GET" : "PUT";
  if (request.method !== expectedMethod) {
    return methodNotAllowed(expectedMethod);
  }
  if (action === "claim" && !(await allowRequest(env, request, "pair:" + sessionId.slice(0, 8)))) {
    return jsonError(429, "rate limit exceeded");
  }
  const token = bearer(request);
  if (!token) {
    return jsonError(401, "claim token required");
  }
  const stub = env.PAIR_SESSIONS.getByName(sessionId);
  if (action === "status") {
    return relayResponse(await stub.status(token));
  }
  const body = await readJSON<{ ciphertext?: string }>(request);
  const ciphertext = String(body.ciphertext ?? "");
  if (!PAIR_CIPHERTEXT.test(ciphertext)) {
    return jsonError(400, "invalid ciphertext");
  }
  return relayResponse(await stub.claim(token, ciphertext));
}

function parsePairRoute(
  pathname: string,
): { sessionId: string; action: "status" | "claim" } | null {
  const parts = pathname.split("/").filter(Boolean);
  if (parts.length < 3 || parts[0] !== "v1" || parts[1] !== "pair-sessions") {
    return null;
  }
  const sessionId = parts[2];
  if (!ROOM_ID.test(sessionId)) {
    return null;
  }
  if (parts.length === 3) {
    return { sessionId, action: "status" };
  }
  if (parts.length === 4 && parts[3] === "claim") {
    return { sessionId, action: "claim" };
  }
  return null;
}

async function connectLanding(url: URL, env: RuntimeEnv): Promise<Response> {
  const roomId = url.pathname.slice("/c/".length);
  if (!ROOM_ID.test(roomId)) {
    return notFound();
  }
  const info = await env.ROOMS.getByName(roomId).publicInfo();
  if (!info.exists) {
    return new Response("Sonar Connect room not found.", {
      status: 404,
      headers: { "Content-Type": "text/plain; charset=utf-8" },
    });
  }
  return new Response(landingHTML(), {
    headers: {
      "Content-Type": "text/html; charset=utf-8",
      "Cache-Control": "no-store",
      "Content-Security-Policy":
        "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
      "Referrer-Policy": "no-referrer",
      "X-Content-Type-Options": "nosniff",
    },
  });
}

function parseRoomRoute(
  pathname: string,
):
  | {
      roomId: string;
      action: "guest" | "sessions" | "control" | "tunnel" | "peers" | "peer";
      fingerprint: string;
    }
  | null {
  const parts = pathname.split("/").filter(Boolean);
  if (parts.length < 4 || parts[0] !== "v1" || parts[1] !== "rooms") {
    return null;
  }
  const roomId = parts[2];
  if (!ROOM_ID.test(roomId)) {
    return null;
  }
  if (parts.length === 4) {
    const action = parts[3];
    if (action === "guest" || action === "sessions" || action === "control" || action === "tunnel" || action === "peers") {
      return { roomId, action, fingerprint: "" };
    }
  }
  if (parts.length === 5 && parts[3] === "peers") {
    return { roomId, action: "peer", fingerprint: parts[4].toLowerCase() };
  }
  return null;
}

export async function matchesDeploymentPassword(request: Request, env: RuntimeEnv): Promise<boolean> {
  const expected = String(env.CONNECT_HOST_SECRET ?? "").trim();
  if (!expected) {
    return true;
  }
  const provided = String(request.headers.get("X-Sonar-Host-Secret") ?? "");
  return secureEqual(expected, provided);
}

async function allowRequest(env: RuntimeEnv, request: Request, scope: string): Promise<boolean> {
  if (!env.CONNECT_RATE_LIMITER) {
    return true;
  }
  const actor =
    request.headers.get("CF-Connecting-IP") ??
    request.headers.get("X-Forwarded-For") ??
    "local";
  return (await env.CONNECT_RATE_LIMITER.limit({ key: `${scope}:${actor}` })).success;
}

function bearer(request: Request): string | null {
  const value = String(request.headers.get("Authorization") ?? "");
  if (!value.startsWith("Bearer ")) {
    return null;
  }
  return value.slice("Bearer ".length).trim() || null;
}

function isWebSocket(request: Request): boolean {
  return request.headers.get("Upgrade")?.toLowerCase() === "websocket";
}

async function readJSON<T>(request: Request): Promise<T> {
  try {
    return (await request.json()) as T;
  } catch {
    return {} as T;
  }
}

function relayResponse(
  result: { ok: true } | { ok: false; status: number; error: string },
): Response {
  if (!result.ok) {
    return jsonError(result.status, result.error);
  }
  const body = { ...result } as Record<string, unknown>;
  delete body.ok;
  return Response.json(body);
}

function jsonError(status: number, error: string): Response {
  return Response.json({ error }, { status });
}

function notFound(): Response {
  return jsonError(404, "not found");
}

function methodNotAllowed(allow: string): Response {
  return new Response("method not allowed", {
    status: 405,
    headers: { Allow: allow },
  });
}

function landingHTML(): string {
  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <meta name="referrer" content="no-referrer">
  <title>Sonar Connect</title>
  <style>
    :root { color-scheme: dark; font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, sans-serif; }
    body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #0c0d10; color: #f5f5f5; }
    main { width: min(440px, calc(100vw - 40px)); padding: 32px; border: 1px solid #2a2d35; border-radius: 18px; background: #15171c; }
    .mark { width: 42px; height: 42px; display: grid; place-items: center; border-radius: 12px; background: #22262e; }
    h1 { font-size: 24px; margin: 22px 0 10px; }
    p { color: #a8acb5; line-height: 1.55; margin: 0 0 14px; }
    code { color: #e6e8ec; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; word-break: break-all; }
    .note { margin-top: 22px; padding-top: 18px; border-top: 1px solid #2a2d35; font-size: 12px; color: #777d89; }
  </style>
</head>
<body>
  <main>
    <div class="mark" aria-hidden="true">
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6">
        <circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="12" r="2.5"/><path d="M8.5 12h7"/>
      </svg>
    </div>
    <h1>Sonar Connect invitation</h1>
    <p>Open this complete URL in the Sonar desktop app. This invitation stays valid until you regenerate it in Sonar.</p>
    <p><code id="url">Copy the address from your browser's location bar.</code></p>
    <div class="note">The secret and host fingerprint stay after <strong>#</strong>. They are never sent to this relay.</div>
  </main>
</body>
</html>`;
}

