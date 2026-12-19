import {
  evictDurableObject,
  runDurableObjectAlarm,
  runInDurableObject,
  SELF,
  env,
} from "cloudflare:test";
import { describe, expect, it } from "vitest";
import { matchesDeploymentPassword } from "../src/index";
import { sha256Hex } from "../src/crypto";
import type { ConnectRoom } from "../src/room";

const HOST_SECRET = "test-deployment-password";
const BASE = "https://relay.test";

type Room = { roomId: string; hostToken: string };

describe("Sonar Connect relay", () => {
  it("creates rooms, checks the optional host password, serves a landing page, and gates sessions on a live host", async () => {
    const wrong = await SELF.fetch(`${BASE}/v1/rooms`, {
      method: "POST",
      headers: { "X-Sonar-Host-Secret": "wrong" },
    });
    expect(wrong.status).toBe(403);

    const room = await createRoom();
    expect(room.roomId.length).toBeGreaterThanOrEqual(16);
    expect(room.hostToken.length).toBeGreaterThanOrEqual(32);

    const health = await SELF.fetch(`${BASE}/healthz`);
    expect(await health.json()).toEqual({ ok: true });

    const landing = await SELF.fetch(`${BASE}/c/${room.roomId}`);
    expect(landing.status).toBe(200);
    expect(await landing.text()).toContain("Sonar Connect invitation");

    const offlineSession = await createClientSession(room.roomId, null);
    expect(offlineSession.status).toBe(409);

    const control = await openWebSocket(room, "control", room.hostToken);
    const unauthorizedControl = await SELF.fetch(
      `${BASE}/v1/rooms/${room.roomId}/control`,
      { headers: websocketHeaders("not-the-host-token") },
    );
    expect(unauthorizedControl.status).toBe(401);

    const openGuestResponse = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/guest`, {
      method: "PUT",
      headers: {
        Authorization: `Bearer ${room.hostToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ ttlSeconds: 600 }),
    });
    expect(openGuestResponse.status).toBe(200);

    const controlMessage = nextMessage(control);
    const clientSession = await createClientSession(room.roomId, null);
    expect(clientSession.status).toBe(200);
    const session = (await clientSession.json()) as {
      ticket: string;
      sessionId: string;
      role: string;
    };
    expect(session.role).toBe("client");
    expect(session.ticket.length).toBeGreaterThan(30);
    const opened = JSON.parse((await controlMessage) as string) as {
      type: string;
      sessionId: string;
    };
    expect(opened).toEqual({ type: "open-session", sessionId: session.sessionId });

    const secondGuestSession = await createClientSession(room.roomId, null);
    expect(secondGuestSession.status).toBe(200);

    const closeGuestResponse = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/guest`, {
      method: "DELETE",
      headers: { Authorization: `Bearer ${room.hostToken}` },
    });
    expect(closeGuestResponse.status).toBe(200);
    const closedInvite = await createClientSession(room.roomId, null);
    expect(closedInvite.status).toBe(403);

    const hostSessionResponse = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/sessions`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${room.hostToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ role: "host", sessionId: session.sessionId }),
    });
    expect(hostSessionResponse.status).toBe(200);
    const hostSession = (await hostSessionResponse.json()) as { role: string };
    expect(hostSession.role).toBe("host");

    control.close();
  });

  it("pairs tunnels, buffers early bytes, relays both directions, preserves hibernated sockets, and rejects reused tickets", async () => {
    const room = await createRoom();
    const control = await openWebSocket(room, "control", room.hostToken);
    await openGuest(room);
    const controlMessage = nextMessage(control);
    const clientSession = (await (await createClientSession(room.roomId, null)).json()) as {
      ticket: string;
      sessionId: string;
    };
    await controlMessage;

    const clientTunnel = await openTunnel(room, clientSession.ticket);
    const early = new TextEncoder().encode("hello before the host arrives");
    clientTunnel.send(early.buffer);

    const hostSessionResponse = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/sessions`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${room.hostToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ role: "host", sessionId: clientSession.sessionId }),
    });
    const hostSession = (await hostSessionResponse.json()) as { ticket: string };
    const [hostTunnel, hostMessage] = await openTunnelWithMessage(room, hostSession.ticket);
    expect(new Uint8Array((await hostMessage) as ArrayBuffer)).toEqual(early);

    const stub = env.ROOMS.getByName(room.roomId);
    await evictDurableObject(stub);

    const afterWake = nextMessage(hostTunnel);
    clientTunnel.send(new TextEncoder().encode("after wake").buffer);
    expect(new TextDecoder().decode((await afterWake) as ArrayBuffer)).toBe("after wake");

    const reverse = nextMessage(clientTunnel);
    hostTunnel.send(new TextEncoder().encode("host reply").buffer);
    expect(new TextDecoder().decode((await reverse) as ArrayBuffer)).toBe("host reply");

    await openGuest(room);
    const afterWakeControl = nextMessage(control);
    const secondSession = await createClientSession(room.roomId, null);
    expect(secondSession.status).toBe(200);
    expect(JSON.parse((await afterWakeControl) as string)).toMatchObject({ type: "open-session" });

    const reused = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/tunnel`, {
      headers: websocketHeaders(clientSession.ticket),
    });
    expect(reused.status).toBe(401);

    const closeEvent = nextClose(clientTunnel);
    hostTunnel.close(1000, "done");
    await closeEvent;

    const attached = await runInDurableObject(stub, (_instance, state) => {
      return {
        controls: state.getWebSockets("host-control").length,
        tunnels: state.getWebSockets("tunnel").length,
      };
    });
    expect(attached.controls).toBe(1);
    expect(attached.tunnels).toBe(0);
    control.close();
  });

  it("authorizes reconnect tokens, revokes them immediately, and clears expiring guest windows with an alarm", async () => {
    const room = await createRoom();
    const control = await openWebSocket(room, "control", room.hostToken);
    const rawClientToken = "client-reconnect-token-with-enough-entropy";
    const tokenHash = await sha256Hex(rawClientToken);
    const register = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/peers`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${room.hostToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        fingerprint: "a".repeat(64),
        name: "Alice laptop",
        tokenHash,
      }),
    });
    expect(register.status).toBe(200);

    await openGuest(room, 1);
    const session = await createClientSession(room.roomId, rawClientToken);
    expect(session.status).toBe(200);

    const revoke = await SELF.fetch(
      `${BASE}/v1/rooms/${room.roomId}/peers/${"a".repeat(64)}`,
      {
        method: "DELETE",
        headers: { Authorization: `Bearer ${room.hostToken}` },
      },
    );
    expect(revoke.status).toBe(200);

    const afterRevoke = await createClientSession(room.roomId, rawClientToken);
    expect(afterRevoke.status).toBe(401);

    const stub = env.ROOMS.getByName(room.roomId) as DurableObjectStub<ConnectRoom>;
    await new Promise((resolve) => setTimeout(resolve, 1_100));
    await runDurableObjectAlarm(stub);
    const info = await stub.debugInfo();
    expect(info.guestUntil).toBe(0);
    expect(info.peerCount).toBe(0);

    control.close();
  });

  it("keeps an open-ended guest window reusable until the host closes it", async () => {
    const room = await createRoom();
    const control = await openWebSocket(room, "control", room.hostToken);
    await openGuest(room);

    const stub = env.ROOMS.getByName(room.roomId) as DurableObjectStub<ConnectRoom>;
    await runDurableObjectAlarm(stub);
    expect((await stub.debugInfo()).guestOpen).toBe(true);

    for (let attempt = 0; attempt < 2; attempt++) {
      const session = await createClientSession(room.roomId, null);
      expect(session.status).toBe(200);
    }

    const closeGuestResponse = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/guest`, {
      method: "DELETE",
      headers: { Authorization: `Bearer ${room.hostToken}` },
    });
    expect(closeGuestResponse.status).toBe(200);
    const info = await stub.debugInfo();
    expect(info.guestOpen).toBe(false);
    expect(info.guestUntil).toBe(0);
    expect((await createClientSession(room.roomId, null)).status).toBe(403);
    control.close();
  });

  it("treats CONNECT_HOST_SECRET as optional", async () => {
    const request = new Request(`${BASE}/v1/rooms`, { method: "POST" });
    expect(await matchesDeploymentPassword(request, { CONNECT_HOST_SECRET: "" } as never)).toBe(true);
    expect(
      await matchesDeploymentPassword(
        new Request(`${BASE}/v1/rooms`, {
          method: "POST",
          headers: { "X-Sonar-Host-Secret": HOST_SECRET },
        }),
        { CONNECT_HOST_SECRET: HOST_SECRET } as never,
      ),
    ).toBe(true);
  });

  it("rejects malformed routes and peer credentials without creating state", async () => {
    expect((await SELF.fetch(`${BASE}/v1/rooms`)).status).toBe(405);
    expect((await SELF.fetch(`${BASE}/c/not-a-room`)).status).toBe(404);
    expect((await SELF.fetch(`${BASE}/c/${"a".repeat(64)}`)).status).toBe(404);

    const room = await createRoom();
    const control = await openWebSocket(room, "control", room.hostToken);
    expect(
      (
        await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/control`, {
          headers: { Authorization: `Bearer ${room.hostToken}` },
        })
      ).status,
    ).toBe(426);

    const invalidPeer = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/peers`, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${room.hostToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ fingerprint: "bad", name: "nope", tokenHash: "bad" }),
    });
    expect(invalidPeer.status).toBe(400);

    const revoked = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/peers/bad`, {
      method: "DELETE",
      headers: { Authorization: `Bearer ${room.hostToken}` },
    });
    expect(revoked.status).toBe(400);
    control.close();
  });
});

async function createRoom(): Promise<Room> {
  const response = await SELF.fetch(`${BASE}/v1/rooms`, {
    method: "POST",
    headers: { "X-Sonar-Host-Secret": HOST_SECRET },
  });
  expect(response.status).toBe(200);
  return (await response.json()) as Room;
}

async function openGuest(room: Room, ttlSeconds?: number): Promise<void> {
  const response = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/guest`, {
    method: "PUT",
    headers: {
      Authorization: `Bearer ${room.hostToken}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(ttlSeconds === undefined ? {} : { ttlSeconds }),
  });
  expect(response.status).toBe(200);
}

async function createClientSession(roomId: string, clientToken: string | null): Promise<Response> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (clientToken) {
    headers.Authorization = `Bearer ${clientToken}`;
  }
  return SELF.fetch(`${BASE}/v1/rooms/${roomId}/sessions`, {
    method: "POST",
    headers,
    body: JSON.stringify({ role: "client" }),
  });
}

function websocketHeaders(token: string): HeadersInit {
  return {
    Upgrade: "websocket",
    Authorization: `Bearer ${token}`,
  };
}

async function openWebSocket(room: Room, action: "control" | "tunnel", token: string): Promise<WebSocket> {
  const response = await SELF.fetch(
    `${BASE}/v1/rooms/${room.roomId}/${action}`,
    { headers: websocketHeaders(token) },
  );
  expect(response.status).toBe(101);
  const ws = response.webSocket;
  expect(ws).not.toBeNull();
  ws!.accept();
  await waitOpen(ws!);
  return ws!;
}

async function openTunnel(room: Room, ticket: string): Promise<WebSocket> {
  return openWebSocket(room, "tunnel", ticket);
}

async function openTunnelWithMessage(
  room: Room,
  ticket: string,
): Promise<[WebSocket, Promise<string | ArrayBuffer>]> {
  const response = await SELF.fetch(`${BASE}/v1/rooms/${room.roomId}/tunnel`, {
    headers: websocketHeaders(ticket),
  });
  expect(response.status).toBe(101);
  const ws = response.webSocket!;
  const message = nextMessage(ws);
  ws.accept();
  await waitOpen(ws);
  return [ws, message];
}

function waitOpen(ws: WebSocket): Promise<void> {
  if (ws.readyState === WebSocket.OPEN) {
    return Promise.resolve();
  }
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("websocket open timed out")), 3_000);
    ws.addEventListener(
      "open",
      () => {
        clearTimeout(timer);
        resolve();
      },
      { once: true },
    );
  });
}

function nextMessage(ws: WebSocket): Promise<string | ArrayBuffer> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("websocket message timed out")), 3_000);
    ws.addEventListener(
      "message",
      (event) => {
        clearTimeout(timer);
        const data = event.data;
        if (data instanceof Blob) {
          void data.arrayBuffer().then(resolve, reject);
          return;
        }
        resolve(data as string | ArrayBuffer);
      },
      { once: true },
    );
  });
}

function nextClose(ws: WebSocket): Promise<void> {
  if (ws.readyState === WebSocket.CLOSED) {
    return Promise.resolve();
  }
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("websocket close timed out")), 3_000);
    ws.addEventListener(
      "close",
      () => {
        clearTimeout(timer);
        resolve();
      },
      { once: true },
    );
  });
}
