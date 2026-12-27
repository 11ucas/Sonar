import type { BridgeEnv } from "./env";
import { createIssueComment } from "./github";
import { errorMessage, escapeHtml, timingSafeEqual } from "./text";

export interface TelegramEntity {
  type?: string;
  url?: string;
}

export interface TelegramMessage {
  message_id?: number;
  text?: string;
  chat?: { id?: number | string };
  from?: { id?: number | string };
  entities?: TelegramEntity[];
  reply_to_message?: TelegramMessage;
}

export interface TelegramUpdate {
  message?: TelegramMessage;
}

export interface IssueTarget {
  owner: string;
  repo: string;
  issue: number;
}

const ISSUE_URL = /^https:\/\/github\.com\/([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)\/issues\/(\d+)(?:[#?].*)?$/;

export function parseIssueUrl(url: string): IssueTarget | null {
  const match = url.match(ISSUE_URL);
  if (!match) return null;
  return { owner: match[1], repo: match[2], issue: Number(match[3]) };
}

export function issueTargetFromReply(message: TelegramMessage): IssueTarget | null {
  for (const entity of message.entities ?? []) {
    if (entity.type === "text_link" && entity.url) {
      const target = parseIssueUrl(entity.url);
      if (target) return target;
    }
  }
  if (message.text) {
    const match = message.text.match(/https:\/\/github\.com\/[^\s]+\/issues\/\d+/);
    if (match) return parseIssueUrl(match[0]);
  }
  return null;
}

export async function sendTelegramMessage(
  env: BridgeEnv,
  text: string,
  replyToMessageId?: number,
): Promise<void> {
  const token = env.TELEGRAM_BOT_TOKEN?.trim();
  const chatId = env.TELEGRAM_CHAT_ID?.trim();
  if (!token || !chatId) throw new Error("Telegram credentials are not configured");
  const payload: Record<string, unknown> = {
    chat_id: chatId,
    text,
    parse_mode: "HTML",
    link_preview_options: { is_disabled: true },
  };
  if (replyToMessageId) payload.reply_to_message_id = replyToMessageId;
  const response = await fetch(`https://api.telegram.org/bot${token}/sendMessage`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) {
    throw new Error(
      `Telegram sendMessage failed: ${response.status} ${await response.text().catch(() => "")}`,
    );
  }
}

function allowedUserIds(value: string | undefined): Set<string> {
  return new Set(
    (value ?? "")
      .split(/[,\s]+/)
      .map((id) => id.trim())
      .filter(Boolean),
  );
}

export async function handleTelegramUpdate(request: Request, env: BridgeEnv): Promise<Response> {
  const secret = env.TELEGRAM_WEBHOOK_SECRET ?? "";
  if (!secret) {
    return Response.json({ error: "telegram webhook secret is not configured" }, { status: 500 });
  }
  const provided = request.headers.get("x-telegram-bot-api-secret-token") ?? "";
  if (!timingSafeEqual(provided, secret)) {
    return Response.json({ error: "invalid secret" }, { status: 401 });
  }

  let update: TelegramUpdate;
  try {
    update = (await request.json()) as TelegramUpdate;
  } catch {
    return Response.json({ error: "invalid JSON body" }, { status: 400 });
  }

  const message = update.message;
  if (!message?.from) return Response.json({ ok: true, ignored: true });

  const allowed = allowedUserIds(env.TELEGRAM_ALLOWED_USER_IDS);
  const chatId = env.TELEGRAM_CHAT_ID?.trim() ?? "";
  if (!allowed.has(String(message.from.id)) || String(message.chat?.id ?? "") !== chatId) {
    return Response.json({ ok: true, ignored: true });
  }

  if (!message.reply_to_message) return Response.json({ ok: true, ignored: true });

  const target = issueTargetFromReply(message.reply_to_message);
  if (!target) {
    await sendTelegramMessage(env, "没有从被回复的消息里找到 issue 链接。", message.message_id).catch(
      (error) => console.error("telegram reply target error", error),
    );
    return Response.json({ ok: true });
  }

  const text = (message.text ?? "").trim();
  if (!text) return Response.json({ ok: true, ignored: true });

  const repo = `${target.owner}/${target.repo}`;
  const issueUrl = `https://github.com/${repo}/issues/${target.issue}`;
  try {
    await createIssueComment(env, repo, target.issue, text);
    await sendTelegramMessage(
      env,
      `✅ 已评论到 <a href="${issueUrl}">#${target.issue}</a>`,
      message.message_id,
    );
  } catch (error) {
    console.error("telegram reply failed", error);
    await sendTelegramMessage(
      env,
      `⚠️ 评论失败：${escapeHtml(errorMessage(error))}`,
      message.message_id,
    ).catch(() => {});
  }
  return Response.json({ ok: true });
}