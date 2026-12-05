# Sonar Connect relay

`connectivity/` is the self-hosted Cloudflare Worker used by Sonar Connect. It
creates one relay room per host and pairs short-lived client and host WebSocket
tunnels. The relay forwards opaque encrypted bytes; Sonar performs its normal
Ed25519 mTLS handshake and pinned-certificate verification inside that tunnel.

## Requirements

- Node.js 22 or newer
- A Cloudflare account with Workers and Durable Objects enabled
- A custom domain or `workers.dev` HTTPS hostname

Dependencies are pinned in `package-lock.json`. Account IDs, routes, secrets,
and deployed URLs are intentionally not committed.

## Local development

```bash
cd connectivity
npm ci
cp .dev.vars.example .dev.vars
npm run dev -- --port 8787
```

Use `http://127.0.0.1:8787` as the relay URL in Sonar only for local
development. Every non-loopback relay URL must use HTTPS.

Run the Worker tests and bundle check with:

```bash
npm run typecheck
npm test
npm run deploy:dry-run
```

The Vitest suite runs in the Workers runtime and covers room creation, optional
deployment-password checks, guest windows, single-use session tickets,
host/client WebSocket pairing, early-frame buffering, binary forwarding,
hibernation, reconnect-token registration, revocation, alarms, and the landing
page.

## Deploy

1. Authenticate Wrangler:

   ```bash
   npx wrangler login
   ```

2. Optionally set a deployment password. This blocks unauthenticated room
   creation. It is not used for file access or pairing inside the tunnel.
   Enter the same value in Sonar's **Settings → Sonar Connect → Advanced →
   Deployment Password**, or export `SONAR_CONNECT_HOST_SECRET` for a CLI
   host:

   ```bash
   npx wrangler secret put CONNECT_HOST_SECRET
   ```

3. Deploy:

   ```bash
   npm run deploy
   ```

4. For a self-hosted relay, pass the resulting HTTPS origin, such as
   `https://connect.example.com`, with `--relay` or in Sonar's Sonar Connect
   settings. The desktop app and CLI use the hosted relay by default. Do not
   include `/c/<room>`; Sonar adds the room path itself.

The `CONNECT_RATE_LIMITER` binding in `wrangler.jsonc` rate-limits room
creation and room API traffic. Durable Object SQLite state and migrations are
declared in the same file.

## Relay API

| Method | Route | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Deployment health check |
| `POST` | `/v1/rooms` | Create a room and host token |
| `PUT`, `DELETE` | `/v1/rooms/:room/guest` | Open or close the 10-minute guest window |
| `POST` | `/v1/rooms/:room/sessions` | Issue a 30-second client or host tunnel ticket |
| `GET` | `/v1/rooms/:room/control` | Host control WebSocket |
| `GET` | `/v1/rooms/:room/tunnel` | Per-connection tunnel WebSocket |
| `POST` | `/v1/rooms/:room/peers` | Register a client reconnect-token hash |
| `DELETE` | `/v1/rooms/:room/peers/:fingerprint` | Revoke a client token |
| `GET` | `/c/:room` | Static invitation landing page |

The host control socket is authenticated with the room's random host token.
Tunnels require a single-use ticket. Client reconnect tokens are accepted only
while their SHA-256 hash remains registered in the room.

## Security model

- Invitation secrets and the host certificate fingerprint live in the URL
  fragment. Browsers do not send fragments to the Worker, and Sonar never puts
  them in Worker requests, SQLite, or logs.
- The Worker sees only opaque WebSocket bytes. Files, paths, search terms,
  pairing secrets, and inner mTLS traffic are not stored or logged.
- The Worker stores a host-token hash and client-token hashes, never the raw
  tokens or invitation secret.
- Each tunnel WebSocket carries one inner HTTP/TLS connection. Frames are
  limited to 64 KiB and buffered early data is capped at 1 MiB.
- Invitations are single use and expire after ten minutes. Tunnel tickets
  expire after 30 seconds. Guest admission is consumed when the client session
  is created.
- If a saved room is rejected after redeployment or data loss, Sonar enters an
  explicit error state. **Reset Room** creates a fresh room and requires clients
  to pair again.
- Revoking a client removes local mTLS trust first, closes existing relay
  tunnels, then best-effort deletes the Worker token.

The deployment password is optional. When absent, anyone who can reach
`POST /v1/rooms` can create a room; the inner mTLS boundary still protects file
access, but setting `CONNECT_HOST_SECRET` is recommended for public relays.
