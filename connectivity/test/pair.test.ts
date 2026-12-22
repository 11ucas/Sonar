import { env, runDurableObjectAlarm, runInDurableObject, SELF } from "cloudflare:test";
import { describe, expect, it } from "vitest";
import type { PairSession } from "../src/pair";

const HOST_SECRET = "test-deployment-password";
const BASE = "https://relay.test";
const PUBLIC_KEY = "A".repeat(43);
const CIPHERTEXT = "B".repeat(96);

type Created = { sessionId: string; claimToken: string; expiresAt: number };

async function createSession(): Promise<Created> {
  const response = await SELF.fetch(`${BASE}/v1/pair-sessions`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Sonar-Host-Secret": HOST_SECRET,
    },
    body: JSON.stringify({ publicKey: PUBLIC_KEY }),
  });
  expect(response.status).toBe(200);
  return (await response.json()) as Created;
}

describe("Sonar Connect phone pairing sessions", () => {
  it("requires the deployment password and validates the public key", async () => {
    const denied = await SELF.fetch(`${BASE}/v1/pair-sessions`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Sonar-Host-Secret": "wrong" },
      body: JSON.stringify({ publicKey: PUBLIC_KEY }),
    });
    expect(denied.status).toBe(403);

    const invalid = await SELF.fetch(`${BASE}/v1/pair-sessions`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Sonar-Host-Secret": HOST_SECRET },
      body: JSON.stringify({ publicKey: "short" }),
    });
    expect(invalid.status).toBe(400);
  });

  it("hands a single encrypted response from the phone back to the desktop", async () => {
    const created = await createSession();
    expect(created.sessionId.length).toBeGreaterThanOrEqual(16);
    expect(created.claimToken.length).toBeGreaterThanOrEqual(32);
    expect(created.expiresAt).toBeGreaterThan(Date.now());

    const pending = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}`, {
      headers: { Authorization: `Bearer ${created.claimToken}` },
    });
    expect(pending.status).toBe(200);
    expect(await pending.json()).toEqual({ state: "pending" });

    const missingToken = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}`);
    expect(missingToken.status).toBe(401);

    const wrongToken = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}/claim`, {
      method: "PUT",
      headers: { Authorization: "Bearer wrong-token", "Content-Type": "application/json" },
      body: JSON.stringify({ ciphertext: CIPHERTEXT }),
    });
    expect(wrongToken.status).toBe(403);

    const badCiphertext = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}/claim`, {
      method: "PUT",
      headers: { Authorization: `Bearer ${created.claimToken}`, "Content-Type": "application/json" },
      body: JSON.stringify({ ciphertext: "not base64!" }),
    });
    expect(badCiphertext.status).toBe(400);

    const claim = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}/claim`, {
      method: "PUT",
      headers: { Authorization: `Bearer ${created.claimToken}`, "Content-Type": "application/json" },
      body: JSON.stringify({ ciphertext: CIPHERTEXT }),
    });
    expect(claim.status).toBe(200);

    const claimed = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}`, {
      headers: { Authorization: `Bearer ${created.claimToken}` },
    });
    expect(claimed.status).toBe(200);
    expect(await claimed.json()).toEqual({ state: "claimed", ciphertext: CIPHERTEXT });

    const secondClaim = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}/claim`, {
      method: "PUT",
      headers: { Authorization: `Bearer ${created.claimToken}`, "Content-Type": "application/json" },
      body: JSON.stringify({ ciphertext: CIPHERTEXT }),
    });
    expect(secondClaim.status).toBe(409);
  });

  it("expires unfinished sessions and clears them on alarm", async () => {
    const created = await createSession();
    const stub = env.PAIR_SESSIONS.getByName(created.sessionId) as DurableObjectStub<PairSession>;
    await runInDurableObject(stub, async (_instance, state) => {
      const meta = await state.storage.get<{ expiresAt: number }>("meta");
      expect(meta).toBeTruthy();
      await state.storage.put("meta", { ...meta!, expiresAt: Date.now() - 1 });
    });
    const expired = await SELF.fetch(`${BASE}/v1/pair-sessions/${created.sessionId}`, {
      headers: { Authorization: `Bearer ${created.claimToken}` },
    });
    expect(expired.status).toBe(410);

    const fresh = await createSession();
    const freshStub = env.PAIR_SESSIONS.getByName(fresh.sessionId) as DurableObjectStub<PairSession>;
    await new Promise((resolve) => setTimeout(resolve, 50));
    await runDurableObjectAlarm(freshStub);
    const gone = await SELF.fetch(`${BASE}/v1/pair-sessions/${fresh.sessionId}`, {
      headers: { Authorization: `Bearer ${fresh.claimToken}` },
    });
    expect(gone.status).toBe(404);
  });
});
