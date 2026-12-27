# Sonar Issue Bridge

`issue-bridge/` is the Cloudflare Worker that connects GitHub issues to
Telegram and lets you trigger the repository's OpenCode agent from Telegram.

- `POST /github` receives the `sonar-agent` GitHub App webhook (Issues and
  Issue comment events), filters out noise, and sends an HTML message to the
  configured Telegram chat.
- `POST /telegram` receives Telegram updates. When you reply to a notification
  message, the Worker posts your reply as a comment on the linked issue under
  the GitHub App identity (`sonar-agent[bot]`). Include `/agent` in the reply to
  trigger `.github/workflows/agent.yml`.

The hosted Worker is deployed at `https://issues.mysonar.app` (custom domain
only, `workers_dev` is disabled).

## Notification rules

- New or reopened issues from other people are pushed.
- New issue comments from other people are pushed. Comments on pull requests
  are ignored.
- Your own comments (`SELF_LOGIN`) and comments from the GitHub App itself
  (`<GITHUB_APP_SLUG>[bot]`) are skipped so Telegram replies do not echo back.
- Comments from `github-actions[bot]` are pushed, so PR creation, CI results,
  and Agent summaries come back to Telegram.

## Requirements

- Node.js 22 or newer
- A Cloudflare account with Workers enabled and the `mysonar.app` zone
- A GitHub App installed on the repository
- A Telegram bot

## GitHub App setup

1. Create a GitHub App (suggested name `Sonar Agent`, slug `sonar-agent`) under
   **Settings → Developer settings → GitHub Apps → New GitHub App**.
2. Set **Webhook URL** to `https://issues.mysonar.app/github` and generate a
   **Webhook secret**.
3. Repository permissions: **Contents: Read and write**, **Issues: Read and
   write**, **Metadata: Read**.
4. Subscribe to **Issues** and **Issue comment** events.
5. Create the App, note its **App ID**, generate a **private key** (`.pem`),
   and install the App on `11ucas/Sonar`.
6. Add the repository secrets used by the workflows:
   - `AGENT_APP_ID`: the App ID
   - `AGENT_APP_PRIVATE_KEY`: the private key contents
   - `OPENCODE_API_KEY`: an OpenCode Console API key (Go / Go Plus personal or
     service account key)
7. Optional repository variables:
   - `AGENT_APP_SLUG`: defaults to `sonar-agent`
   - `OPENCODE_MODEL`: defaults to `opencode-go/deepseek-v4.1-flash`

## Telegram bot setup

1. Create a bot with [@BotFather](https://t.me/BotFather) and note its token.
2. Find your numeric user ID and chat ID (for example by messaging the bot and
   reading `getUpdates`, or with a user-info bot).
3. After the Worker is deployed, register the webhook:

   ```bash
   curl -fsS "https://api.telegram.org/bot<TOKEN>/setWebhook" \
     -H "Content-Type: application/json" \
     -d '{
       "url": "https://issues.mysonar.app/telegram",
       "secret_token": "<TELEGRAM_WEBHOOK_SECRET>",
       "allowed_updates": ["message"]
     }'
   ```

## Worker secrets

Configure these with Wrangler from the `issue-bridge/` directory:

```bash
npx wrangler secret put GITHUB_APP_ID
npx wrangler secret put GITHUB_APP_PRIVATE_KEY
npx wrangler secret put GITHUB_APP_SLUG        # optional, defaults to sonar-agent
npx wrangler secret put GITHUB_WEBHOOK_SECRET
npx wrangler secret put SELF_LOGIN             # your GitHub login, e.g. 11ucas
npx wrangler secret put TELEGRAM_BOT_TOKEN
npx wrangler secret put TELEGRAM_WEBHOOK_SECRET
npx wrangler secret put TELEGRAM_CHAT_ID
npx wrangler secret put TELEGRAM_ALLOWED_USER_IDS  # comma-separated Telegram user IDs
```

`GITHUB_APP_PRIVATE_KEY` accepts a PEM with real newlines or escaped `\n`
sequences. The Worker signs a short-lived RS256 App JWT, exchanges it for an
installation token, and caches tokens in memory.

## Local development

```bash
cd issue-bridge
npm ci
cp .dev.vars.example .dev.vars
npm run dev -- --port 8788
```

Run typecheck, Worker tests, and the bundle check with:

```bash
npm run typecheck
npm test
npm run deploy:dry-run
```

## Deploy

`.github/workflows/deploy-issue-bridge.yml` runs on pushes to `main` that touch
`issue-bridge/src/**`, `wrangler.jsonc`, package files, or the workflow itself.
It runs typecheck, Worker tests, `deploy:dry-run`, and then `wrangler deploy`,
reusing the existing `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` secrets.
The deployment can also be started manually with `workflow_dispatch`.

## API

| Method | Route | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Deployment health check |
| `POST` | `/github` | GitHub App webhook endpoint |
| `POST` | `/telegram` | Telegram Bot webhook endpoint |