import type { BridgeEnv } from "./env";
import { escapeHtml, excerpt, timingSafeEqual } from "./text";

const GITHUB_API = "https://api.github.com";
const GITHUB_HEADERS = {
  Accept: "application/vnd.github+json",
  "X-GitHub-Api-Version": "2022-11-28",
  "User-Agent": "sonar-issue-bridge",
};

export interface GitHubUser {
  login: string;
  type?: string;
  html_url?: string;
}

export interface GitHubLabel {
  name: string;
}

export interface GitHubIssue {
  number: number;
  title: string;
  body?: string | null;
  html_url?: string;
  labels?: GitHubLabel[];
  pull_request?: unknown;
  user?: GitHubUser;
}

export interface GitHubComment {
  id?: number;
  body?: string | null;
  html_url?: string;
  user?: GitHubUser;
}

export interface WebhookPayload {
  action?: string;
  issue?: GitHubIssue;
  comment?: GitHubComment;
  sender?: GitHubUser;
  repository?: { full_name?: string };
  installation?: { id?: number };
}

export type Notification =
  | {
      kind: "issue";
      repo: string;
      issue: GitHubIssue;
      sender: GitHubUser;
      action: string;
    }
  | {
      kind: "comment";
      repo: string;
      issue: GitHubIssue;
      comment: GitHubComment;
      sender: GitHubUser;
    };

export async function verifyGitHubSignature(
  secret: string,
  body: ArrayBuffer,
  header: string | null,
): Promise<boolean> {
  if (!header?.startsWith("sha256=")) return false;
  const expected = header.slice("sha256=".length).toLowerCase();
  if (!/^[0-9a-f]{64}$/.test(expected)) return false;
  const key = await crypto.subtle.importKey(
    "raw",
    new TextEncoder().encode(secret),
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["sign"],
  );
  const signature = await crypto.subtle.sign("HMAC", key, body);
  const actual = [...new Uint8Array(signature)].map((b) => b.toString(16).padStart(2, "0")).join("");
  return timingSafeEqual(actual, expected);
}

function ignoredSender(login: string | undefined, env: BridgeEnv): boolean {
  if (!login) return true;
  const appLogin = `${env.GITHUB_APP_SLUG || "sonar-agent"}[bot]`;
  if (login === appLogin) return true;
  const self = env.SELF_LOGIN?.trim();
  return Boolean(self && login === self);
}

export function classifyWebhook(
  event: string,
  payload: WebhookPayload,
  env: BridgeEnv,
): Notification | null {
  const sender = payload.sender;
  const issue = payload.issue;
  const repo = payload.repository?.full_name;
  if (!sender || !issue || !repo) return null;

  if (event === "issues") {
    if (payload.action !== "opened" && payload.action !== "reopened") return null;
    if (sender.type === "Bot") return null;
    if (ignoredSender(sender.login, env)) return null;
    return { kind: "issue", repo, issue, sender, action: payload.action };
  }

  if (event === "issue_comment") {
    if (payload.action !== "created") return null;
    if (issue.pull_request) return null;
    const comment = payload.comment;
    if (!comment) return null;
    if (ignoredSender(sender.login, env)) return null;
    if (sender.type === "Bot" && sender.login !== "github-actions[bot]") return null;
    return { kind: "comment", repo, issue, comment, sender };
  }

  return null;
}

export function formatNotification(notification: Notification): string {
  const { issue, repo } = notification;
  const issueUrl = issue.html_url || `https://github.com/${repo}/issues/${issue.number}`;
  const title = escapeHtml(issue.title);
  const author = escapeHtml(notification.sender.login);

  if (notification.kind === "issue") {
    const verb = notification.action === "reopened" ? "Reopened issue" : "New issue";
    const labels = (issue.labels ?? []).map((label) => label.name).filter(Boolean);
    const lines = [
      `🐞 <b>${verb} <a href="${issueUrl}">#${issue.number} ${title}</a></b>`,
      `by @${author}${labels.length ? ` · ${escapeHtml(labels.join(", "))}` : ""}`,
    ];
    const body = escapeHtml(excerpt(issue.body));
    if (body) lines.push("", body);
    lines.push("", `<a href="${issueUrl}">Open issue</a>`);
    return lines.join("\n");
  }

  const commentUrl =
    notification.comment.html_url ||
    `${issueUrl}#issuecomment-${notification.comment.id ?? ""}`;
  const prefix = notification.sender.login === "github-actions[bot]" ? "🤖" : "💬";
  const lines = [
    `${prefix} <b>Comment on <a href="${issueUrl}">#${issue.number} ${title}</a></b>`,
    `by @${author}`,
  ];
  const body = escapeHtml(excerpt(notification.comment.body));
  if (body) lines.push("", body);
  lines.push("", `<a href="${commentUrl}">View comment</a>`);
  return lines.join("\n");
}

function pemToBytes(pem: string): Uint8Array<ArrayBuffer> {
  const normalized = pem.replace(/\\n/g, "\n").trim();
  const base64 = normalized
    .replace(/-----BEGIN [^-]+-----/g, "")
    .replace(/-----END [^-]+-----/g, "")
    .replace(/\s+/g, "");
  const binary = atob(base64);
  const bytes = new Uint8Array(new ArrayBuffer(binary.length));
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

function base64UrlFromBytes(bytes: Uint8Array): string {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

function base64UrlFromString(value: string): string {
  return base64UrlFromBytes(new TextEncoder().encode(value));
}

export async function githubAppJwt(
  appId: string,
  privateKeyPem: string,
  now = Math.floor(Date.now() / 1000),
): Promise<string> {
  const header = base64UrlFromString(JSON.stringify({ alg: "RS256", typ: "JWT" }));
  const issuer = /^\d+$/.test(appId) ? Number(appId) : appId;
  const payload = base64UrlFromString(
    JSON.stringify({ iat: now - 60, exp: now + 540, iss: issuer }),
  );
  const unsigned = `${header}.${payload}`;
  const key = await crypto.subtle.importKey(
    "pkcs8",
    pemToBytes(privateKeyPem),
    { name: "RSASSA-PKCS1-v1_5", hash: "SHA-256" },
    false,
    ["sign"],
  );
  const signature = await crypto.subtle.sign(
    "RSASSA-PKCS1-v1_5",
    key,
    new TextEncoder().encode(unsigned),
  );
  return `${unsigned}.${base64UrlFromBytes(new Uint8Array(signature))}`;
}

const installationTokens = new Map<number, { token: string; expiresAt: number }>();
const repoInstallations = new Map<string, number>();

async function appCredentials(env: BridgeEnv): Promise<{ appId: string; key: string }> {
  const appId = env.GITHUB_APP_ID?.trim();
  const key = env.GITHUB_APP_PRIVATE_KEY?.trim();
  if (!appId || !key) throw new Error("GitHub App credentials are not configured");
  return { appId, key };
}

async function installationToken(env: BridgeEnv, installationId: number): Promise<string> {
  const cached = installationTokens.get(installationId);
  if (cached && cached.expiresAt - 60_000 > Date.now()) return cached.token;
  const { appId, key } = await appCredentials(env);
  const jwt = await githubAppJwt(appId, key);
  const response = await fetch(`${GITHUB_API}/app/installations/${installationId}/access_tokens`, {
    method: "POST",
    headers: {
      ...GITHUB_HEADERS,
      Authorization: `Bearer ${jwt}`,
      "Content-Type": "application/json",
    },
    body: "{}",
  });
  if (!response.ok) {
    throw new Error(
      `GitHub installation token failed: ${response.status} ${await response.text().catch(() => "")}`,
    );
  }
  const data = (await response.json()) as { token?: string; expires_at?: string };
  if (!data.token) throw new Error("GitHub installation token response is missing token");
  const expiresAt = data.expires_at ? Date.parse(data.expires_at) : Date.now() + 50 * 60_000;
  installationTokens.set(installationId, { token: data.token, expiresAt });
  return data.token;
}

async function installationForRepo(env: BridgeEnv, repo: string): Promise<number> {
  const cached = repoInstallations.get(repo);
  if (cached) return cached;
  const { appId, key } = await appCredentials(env);
  const jwt = await githubAppJwt(appId, key);
  const response = await fetch(`${GITHUB_API}/repos/${repo}/installation`, {
    headers: { ...GITHUB_HEADERS, Authorization: `Bearer ${jwt}` },
  });
  if (!response.ok) {
    throw new Error(
      `GitHub installation lookup failed: ${response.status} ${await response.text().catch(() => "")}`,
    );
  }
  const data = (await response.json()) as { id?: number };
  if (!data.id) throw new Error("GitHub installation lookup response is missing id");
  repoInstallations.set(repo, data.id);
  return data.id;
}

export async function createIssueComment(
  env: BridgeEnv,
  repo: string,
  issueNumber: number,
  body: string,
): Promise<string> {
  const installationId = await installationForRepo(env, repo);
  const token = await installationToken(env, installationId);
  const response = await fetch(`${GITHUB_API}/repos/${repo}/issues/${issueNumber}/comments`, {
    method: "POST",
    headers: {
      ...GITHUB_HEADERS,
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ body }),
  });
  if (!response.ok) {
    throw new Error(
      `GitHub comment failed: ${response.status} ${await response.text().catch(() => "")}`,
    );
  }
  const data = (await response.json()) as { html_url?: string };
  return data.html_url ?? "";
}
