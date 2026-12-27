import { env, SELF } from "cloudflare:test";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { BridgeEnv } from "../src/env";
import {
  classifyWebhook,
  formatNotification,
  githubAppJwt,
  verifyGitHubSignature,
  type WebhookPayload,
} from "../src/github";
import { issueTargetFromReply, parseIssueUrl } from "../src/telegram";

const bridgeEnv = env as unknown as BridgeEnv;
const BASE = "https://bridge.test";
const WEBHOOK_SECRET = "test-webhook-secret";
const TELEGRAM_SECRET = "test-telegram-secret";

interface FetchCall {
  url: string;
  init?: RequestInit;
}

function jsonResponse(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function installFetch(
  handler: (url: string, init?: RequestInit) => Response | Promise<Response>,
): FetchCall[] {
  const calls: FetchCall[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url =
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      calls.push({ url, init });
      return handler(url, init);
    }),
  );
  return calls;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

async function hmacHex(secret: string, body: string): Promise<string> {
  const key = await crypto.subtle.importKey(
    "raw",
    new TextEncoder().encode(secret),
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["sign"],
  );
  const signature = await crypto.subtle.sign("HMAC", key, new TextEncoder().encode(body));
  return [...new Uint8Array(signature)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

async function signedWebhook(
  event: string,
  payload: unknown,
  secret = WEBHOOK_SECRET,
): Promise<Response> {
  const body = JSON.stringify(payload);
  const signature = await hmacHex(secret, body);
  return SELF.fetch(`${BASE}/github`, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      "x-github-event": event,
      "x-hub-signature-256": `sha256=${signature}`,
    },
    body,
  });
}

function issuePayload(overrides: Record<string, unknown> = {}): WebhookPayload {
  return {
    action: "opened",
    repository: { full_name: "11ucas/Sonar" },
    installation: { id: 777 },
    sender: { login: "alice", type: "User" },
    issue: {
      number: 550,
      title: "Add <bridge> & tests",
      body: "Some **body** text",
      html_url: "https://github.com/11ucas/Sonar/issues/550",
      labels: [{ name: "Bug" }, { name: "P1" }],
      user: { login: "alice", type: "User" },
    },
    ...overrides,
  };
}

function commentPayload(
  login: string,
  type = "User",
  extra: Partial<WebhookPayload> = {},
): WebhookPayload {
  return {
    action: "created",
    repository: { full_name: "11ucas/Sonar" },
    installation: { id: 777 },
    sender: { login, type },
    issue: {
      number: 550,
      title: "Add bridge",
      html_url: "https://github.com/11ucas/Sonar/issues/550",
      labels: [],
    },
    comment: {
      id: 9001,
      body: "hello from comment",
      html_url: "https://github.com/11ucas/Sonar/issues/550#issuecomment-9001",
      user: { login, type },
    },
    ...extra,
  };
}

describe("webhook classification", () => {
  it("notifies on issues from other humans and ignores self and bots", () => {
    expect(classifyWebhook("issues", issuePayload(), bridgeEnv)?.kind).toBe("issue");
    expect(
      classifyWebhook(
        "issues",
        issuePayload({ sender: { login: "11ucas", type: "User" } }),
        bridgeEnv,
      ),
    ).toBeNull();
    expect(
      classifyWebhook(
        "issues",
        issuePayload({ sender: { login: "dependabot[bot]", type: "Bot" } }),
        bridgeEnv,
      ),
    ).toBeNull();
    expect(
      classifyWebhook("issues", issuePayload({ action: "closed" }), bridgeEnv),
    ).toBeNull();
  });

  it("filters issue comments by author, PR status, and bot identity", () => {
    expect(classifyWebhook("issue_comment", commentPayload("alice"), bridgeEnv)?.kind).toBe(
      "comment",
    );
    expect(classifyWebhook("issue_comment", commentPayload("11ucas"), bridgeEnv)).toBeNull();
    expect(
      classifyWebhook("issue_comment", commentPayload("sonar-agent[bot]", "Bot"), bridgeEnv),
    ).toBeNull();
    expect(
      classifyWebhook("issue_comment", commentPayload("github-actions[bot]", "Bot"), bridgeEnv)
        ?.kind,
    ).toBe("comment");
    expect(
      classifyWebhook("issue_comment", commentPayload("other-bot[bot]", "Bot"), bridgeEnv),
    ).toBeNull();

    const pullRequestComment = commentPayload("alice", "User", {
      issue: {
        number: 550,
        title: "PR",
        html_url: "https://github.com/11ucas/Sonar/pull/550",
        pull_request: { url: "https://api.github.com/repos/11ucas/Sonar/pulls/550" },
      },
    });
    expect(classifyWebhook("issue_comment", pullRequestComment, bridgeEnv)).toBeNull();
  });

  it("formats escaped HTML messages with labels, excerpts, and bot prefix", () => {
    const notification = classifyWebhook("issues", issuePayload(), bridgeEnv);
    expect(notification).not.toBeNull();
    const text = formatNotification(notification!);
    expect(text).toContain("New issue");
    expect(text).toContain("#550 Add &lt;bridge&gt; &amp; tests");
    expect(text).toContain("by @alice · Bug, P1");
    expect(text).toContain("Some **body** text");
    expect(text).toContain("https://github.com/11ucas/Sonar/issues/550");

    const botComment = classifyWebhook(
      "issue_comment",
      commentPayload("github-actions[bot]", "Bot"),
      bridgeEnv,
    );
    expect(formatNotification(botComment!)).toContain("🤖 <b>Comment on");
  });
});

describe("signature verification", () => {
  it("accepts valid HMAC signatures and rejects tampered ones", async () => {
    const body = JSON.stringify(issuePayload());
    const signature = await hmacHex(WEBHOOK_SECRET, body);
    const bytes = new TextEncoder().encode(body);
    expect(
      await verifyGitHubSignature(
        WEBHOOK_SECRET,
        bytes.buffer as ArrayBuffer,
        `sha256=${signature}`,
      ),
    ).toBe(true);
    expect(
      await verifyGitHubSignature(
        WEBHOOK_SECRET,
        bytes.buffer as ArrayBuffer,
        `sha256=${"0".repeat(64)}`,
      ),
    ).toBe(false);
    expect(await verifyGitHubSignature(WEBHOOK_SECRET, bytes.buffer as ArrayBuffer, null)).toBe(
      false,
    );
  });
});

describe("GitHub App JWT", () => {
  it("signs a verifiable RS256 JWT with the App ID as issuer", async () => {
    const pair = await crypto.subtle.generateKey(
      {
        name: "RSASSA-PKCS1-v1_5",
        modulusLength: 2048,
        publicExponent: new Uint8Array([1, 0, 1]),
        hash: "SHA-256",
      },
      true,
      ["sign", "verify"],
    );
    const pkcs8 = await crypto.subtle.exportKey("pkcs8", pair.privateKey);
    const base64 = btoa(String.fromCharCode(...new Uint8Array(pkcs8)));
    const pem = `-----BEGIN PRIVATE KEY-----\n${base64.match(/.{1,64}/g)!.join("\n")}\n-----END PRIVATE KEY-----`;

    const token = await githubAppJwt("123456", pem, 1_800_000_000);
    const [header, payload, signature] = token.split(".");
    const decode = (part: string) =>
      JSON.parse(atob(part.replace(/-/g, "+").replace(/_/g, "/")));
    expect(decode(header)).toEqual({ alg: "RS256", typ: "JWT" });
    expect(decode(payload)).toMatchObject({ iss: 123456, iat: 1_799_999_940, exp: 1_800_000_540 });

    const sigBytes = Uint8Array.from(
      atob(signature.replace(/-/g, "+").replace(/_/g, "/")),
      (char) => char.charCodeAt(0),
    );
    const verified = await crypto.subtle.verify(
      "RSASSA-PKCS1-v1_5",
      pair.publicKey,
      sigBytes,
      new TextEncoder().encode(`${header}.${payload}`),
    );
    expect(verified).toBe(true);
  });
});

describe("Telegram reply parsing", () => {
  it("extracts the issue from Telegram text_link entities or text", () => {
    expect(parseIssueUrl("https://github.com/11ucas/Sonar/issues/550")).toEqual({
      owner: "11ucas",
      repo: "Sonar",
      issue: 550,
    });
    expect(parseIssueUrl("https://github.com/11ucas/Sonar/pull/550")).toBeNull();

    const fromEntity = issueTargetFromReply({
      entities: [{ type: "text_link", url: "https://github.com/11ucas/Sonar/issues/12" }],
    });
    expect(fromEntity).toEqual({ owner: "11ucas", repo: "Sonar", issue: 12 });

    const fromText = issueTargetFromReply({
      text: "see https://github.com/11ucas/Sonar/issues/34",
    });
    expect(fromText).toEqual({ owner: "11ucas", repo: "Sonar", issue: 34 });
    expect(issueTargetFromReply({ text: "no link here" })).toBeNull();
  });
});

describe("Worker routes", () => {
  it("serves health checks and rejects invalid webhook signatures", async () => {
    const health = await SELF.fetch(`${BASE}/healthz`);
    expect(health.status).toBe(200);
    expect(await health.json()).toEqual({ ok: true });

    const invalid = await SELF.fetch(`${BASE}/github`, {
      method: "POST",
      headers: { "x-github-event": "issues", "x-hub-signature-256": "sha256=bad" },
      body: "{}",
    });
    expect(invalid.status).toBe(401);

    const ping = await signedWebhook("ping", { zen: "hi" });
    expect(ping.status).toBe(200);
    expect(await ping.json()).toEqual({ ok: true, pong: true });
  });

  it("pushes a new issue to Telegram and skips self comments", async () => {
    const calls = installFetch(() => jsonResponse({ ok: true }));

    const response = await signedWebhook("issues", issuePayload());
    expect(response.status).toBe(200);
    expect(await response.json()).toEqual({ ok: true, notified: true });
    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe("https://api.telegram.org/bot123:test-token/sendMessage");
    const body = JSON.parse(String(calls[0].init?.body)) as {
      chat_id: string;
      text: string;
      parse_mode: string;
    };
    expect(body.chat_id).toBe("42");
    expect(body.parse_mode).toBe("HTML");
    expect(body.text).toContain("Add &lt;bridge&gt; &amp; tests");

    calls.length = 0;
    const selfComment = await signedWebhook("issue_comment", commentPayload("11ucas"));
    expect(await selfComment.json()).toEqual({ ok: true, notified: false });
    expect(calls).toHaveLength(0);
  });

  it("ignores Telegram updates from other users and posts allowed replies as GitHub comments", async () => {
    const calls = installFetch((url) => {
      if (url.endsWith("/repos/11ucas/Sonar/installation")) return jsonResponse({ id: 777 });
      if (url.endsWith("/app/installations/777/access_tokens")) {
        return jsonResponse({ token: "ghs_test", expires_at: "2099-01-01T00:00:00Z" });
      }
      if (url.endsWith("/repos/11ucas/Sonar/issues/550/comments")) {
        return jsonResponse({ html_url: "https://github.com/11ucas/Sonar/issues/550#issuecomment-1" }, 201);
      }
      if (url.includes("api.telegram.org")) return jsonResponse({ ok: true });
      return jsonResponse({ message: "unexpected" }, 500);
    });

    const badSecret = await SELF.fetch(`${BASE}/telegram`, {
      method: "POST",
      headers: { "x-telegram-bot-api-secret-token": "wrong", "content-type": "application/json" },
      body: JSON.stringify({}),
    });
    expect(badSecret.status).toBe(401);

    const update = {
      message: {
        message_id: 200,
        from: { id: 42 },
        chat: { id: 42 },
        text: "/agent 修一下",
        reply_to_message: {
          message_id: 100,
          text: "🐞 New issue #550",
          entities: [
            { type: "text_link", url: "https://github.com/11ucas/Sonar/issues/550" },
          ],
        },
      },
    };

    const outsider = await SELF.fetch(`${BASE}/telegram`, {
      method: "POST",
      headers: {
        "x-telegram-bot-api-secret-token": TELEGRAM_SECRET,
        "content-type": "application/json",
      },
      body: JSON.stringify({
        message: { ...update.message, from: { id: 7 }, chat: { id: 42 } },
      }),
    });
    expect(outsider.status).toBe(200);
    expect(calls).toHaveLength(0);

    const allowed = await SELF.fetch(`${BASE}/telegram`, {
      method: "POST",
      headers: {
        "x-telegram-bot-api-secret-token": TELEGRAM_SECRET,
        "content-type": "application/json",
      },
      body: JSON.stringify(update),
    });
    expect(allowed.status).toBe(200);
    expect(await allowed.json()).toEqual({ ok: true });

    const commentCall = calls.find((call) =>
      call.url.endsWith("/repos/11ucas/Sonar/issues/550/comments"),
    );
    expect(commentCall).toBeDefined();
    expect(JSON.parse(String(commentCall!.init?.body))).toEqual({ body: "/agent 修一下" });
    const commentHeaders = commentCall!.init?.headers as Record<string, string>;
    expect(commentHeaders.Authorization).toBe("Bearer ghs_test");

    const confirmation = calls.find((call) => call.url.includes("api.telegram.org"));
    expect(confirmation).toBeDefined();
    const confirmationBody = JSON.parse(String(confirmation!.init?.body)) as {
      reply_to_message_id: number;
      text: string;
    };
    expect(confirmationBody.reply_to_message_id).toBe(200);
    expect(confirmationBody.text).toContain("#550");
  });

  it("reports GitHub comment failures back to Telegram", async () => {
    const calls = installFetch((url) => {
      if (url.includes("/issues/550/comments")) return jsonResponse({ message: "boom" }, 500);
      if (url.includes("api.telegram.org")) return jsonResponse({ ok: true });
      return jsonResponse({ id: 777, token: "ghs_test", expires_at: "2099-01-01T00:00:00Z" });
    });

    const response = await SELF.fetch(`${BASE}/telegram`, {
      method: "POST",
      headers: {
        "x-telegram-bot-api-secret-token": TELEGRAM_SECRET,
        "content-type": "application/json",
      },
      body: JSON.stringify({
        message: {
          message_id: 201,
          from: { id: 42 },
          chat: { id: 42 },
          text: "please fix",
          reply_to_message: {
            message_id: 101,
            entities: [
              { type: "text_link", url: "https://github.com/11ucas/Sonar/issues/550" },
            ],
          },
        },
      }),
    });
    expect(response.status).toBe(200);

    const failure = calls.find((call) => call.url.includes("api.telegram.org"));
    expect(failure).toBeDefined();
    expect(JSON.parse(String(failure!.init?.body)).text).toContain("评论失败");
  });
});