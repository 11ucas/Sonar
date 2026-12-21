import { DurableObject } from "cloudflare:workers";
import { secureEqual, sha256Hex } from "./crypto";

export const PAIR_TTL_MS = 120_000;

type PairMeta = {
  claimHash: string;
  publicKey: string;
  state: "pending" | "claimed";
  ciphertext?: string;
  expiresAt: number;
};

export type PairResult =
  | { ok: true; [key: string]: unknown }
  | { ok: false; status: number; error: string };

type LoadedSession =
  | { ok: true; meta: PairMeta }
  | { ok: false; status: number; error: string };

export class PairSession extends DurableObject<Env> {
  async init(claimTokenHash: string, publicKey: string, expiresAt: number): Promise<PairResult> {
    if (await this.ctx.storage.get("meta")) {
      return { ok: false, status: 409, error: "pairing session already exists" };
    }
    const meta: PairMeta = {
      claimHash: claimTokenHash,
      publicKey,
      state: "pending",
      expiresAt,
    };
    await this.ctx.storage.put("meta", meta);
    await this.ctx.storage.setAlarm(expiresAt);
    return { ok: true };
  }

  async status(claimToken: string): Promise<PairResult> {
    const loaded = await this.load(claimToken);
    if (!loaded.ok) {
      return loaded;
    }
    if (loaded.meta.state === "claimed") {
      return { ok: true, state: "claimed", ciphertext: loaded.meta.ciphertext ?? "" };
    }
    return { ok: true, state: "pending" };
  }

  async claim(claimToken: string, ciphertext: string): Promise<PairResult> {
    const loaded = await this.load(claimToken);
    if (!loaded.ok) {
      return loaded;
    }
    if (loaded.meta.state !== "pending") {
      return { ok: false, status: 409, error: "pairing session already claimed" };
    }
    await this.ctx.storage.put("meta", { ...loaded.meta, state: "claimed", ciphertext });
    return { ok: true };
  }

  async alarm(): Promise<void> {
    await this.ctx.storage.deleteAll();
  }

  private async load(token: string): Promise<LoadedSession> {
    if (!token) {
      return { ok: false, status: 401, error: "claim token required" };
    }
    const meta = await this.ctx.storage.get<PairMeta>("meta");
    if (!meta) {
      return { ok: false, status: 404, error: "pairing session not found" };
    }
    const hash = await sha256Hex(token);
    if (!secureEqual(meta.claimHash, hash)) {
      return { ok: false, status: 403, error: "invalid claim token" };
    }
    if (Date.now() >= meta.expiresAt) {
      await this.ctx.storage.deleteAll();
      return { ok: false, status: 410, error: "pairing session expired" };
    }
    return { ok: true, meta };
  }
}
