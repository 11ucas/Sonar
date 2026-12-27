import type { BridgeEnv } from "./env";
import {
  classifyWebhook,
  formatNotification,
  verifyGitHubSignature,
  type WebhookPayload,
} from "./github";
import { handleTelegramUpdate, sendTelegramMessage } from "./telegram";

export default {
  async fetch(request: Request, env: BridgeEnv): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/healthz") return Response.json({ ok: true });
    if (url.pathname === "/github") {
      if (request.method !== "POST") return methodNotAllowed("POST");
      return handleGitHubWebhook(request, env);
    }
    if (url.pathname === "/telegram") {
      if (request.method !== "POST") return methodNotAllowed("POST");
      return handleTelegramUpdate(request, env);
    }
    return new Response("not found", { status: 404 });
  },
} satisfies ExportedHandler<BridgeEnv>;

async function handleGitHubWebhook(request: Request, env: BridgeEnv): Promise<Response> {
  const body = await request.arrayBuffer();
  const secret = env.GITHUB_WEBHOOK_SECRET ?? "";
  if (!secret) return Response.json({ error: "webhook secret is not configured" }, { status: 500 });
  if (!(await verifyGitHubSignature(secret, body, request.headers.get("x-hub-signature-256")))) {
    return Response.json({ error: "invalid signature" }, { status: 401 });
  }

  const event = request.headers.get("x-github-event") ?? "";
  if (event === "ping") return Response.json({ ok: true, pong: true });

  let payload: WebhookPayload;
  try {
    payload = JSON.parse(new TextDecoder().decode(body)) as WebhookPayload;
  } catch {
    return Response.json({ error: "invalid JSON body" }, { status: 400 });
  }

  const notification = classifyWebhook(event, payload, env);
  if (!notification) return Response.json({ ok: true, notified: false });

  try {
    await sendTelegramMessage(env, formatNotification(notification));
  } catch (error) {
    console.error("telegram notification failed", error);
    return Response.json({ error: "telegram notification failed" }, { status: 502 });
  }
  return Response.json({ ok: true, notified: true });
}

function methodNotAllowed(allow: string): Response {
  return new Response("method not allowed", { status: 405, headers: { Allow: allow } });
}