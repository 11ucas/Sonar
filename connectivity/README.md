# Sonar Connect relay

`connectivity/` is the Cloudflare Worker used by Sonar Connect. It creates one
relay room per host and pairs client and host WebSocket tunnels. The relay
forwards opaque encrypted bytes; Sonar performs its normal Ed25519 mTLS
handshake and pinned-certificate verification inside that tunnel.

The hosted relay is deployed at `https://connect.mysonar.app`. The Worker is
bound to that custom domain only (`workers_dev` is disabled). The same source
can be self-hosted with your own account or domain.

## Requirements

- Node.js 22 or newer
- A Cloudflare account with Workers and Durable Objects enabled
- A custom domain in that Cloudflare account for the hosted custom domain route

Dependencies are pinned in `package-lock.json`. Account IDs, routes, secrets,
and deployed custom domains are configured through Wrangler or GitHub secrets.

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
deployment-password checks, persistent and timed guest windows, single-use
session tickets, host/client WebSocket pairing, early-frame buffering, binary
forwarding, hibernation, reconnect-token registration, revocation, alarms, and
the landing page.

## Deploy

### Hosted relay (automatic)

`.github/workflows/deploy-connectivity.yml` runs on pushes to `main` that
touch `connectivity/src/**`, `wrangler.jsonc`, package files, or the workflow
itself. It runs typecheck, Worker tests, `deploy:dry-run`, and then
`wrangler deploy`. Add these repository secrets in GitHub:

- `CLOUDFLARE_API_TOKEN`: Workers Scripts / Workers Routes / DNS edit access for
  the `mysonar.app` zone and account
- `CLOUDFLARE_ACCOUNT_ID`: the Cloudflare account ID that owns the Worker and
  the `mysonar.app` zone

The custom domain route `connect.mysonar.app` is declared in
`wrangler.jsonc` with `custom_domain: true`. Wrangler creates the DNS record
and certificate on deploy. The deployment can also be started manually with
`workflow_dispatch`.

### Self-hosted relay

1. Authenticate Wrangler:

   ```bash
   npx wrangler login
   ```

2. Optionally set a deployment password. This blocks unauthenticated room
   creation. It is not used for file access or pairing inside the tunnel. Set
   the same value through `SONAR_CONNECT_HOST_SECRET`, `--host-secret-file`,
   or the system keychain entry for Sonar Connect:

   ```bash
   npx wrangler secret put CONNECT_HOST_SECRET
   ```

3. Adjust the `routes` entry in `wrangler.jsonc` to your own domain (or
   remove it and enable `workers_dev`) and deploy:

   ```bash
   npm run deploy
   ```

4. Point Sonar at the resulting HTTPS origin, such as
   `https://connect.example.com`, with `--relay`, the
   `SONAR_CONNECT_BASE_URL` environment variable, or `[connect] relay_url` in
   `config.toml`. Do not include `/c/<room>`; Sonar adds the room path itself.

The `CONNECT_RATE_LIMITER` binding in `wrangler.jsonc` rate-limits room
creation and room API traffic. Durable Object SQLite state and migrations are
declared in the same file.

## Relay API

| Method | Route | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Deployment health check |
| `POST` | `/v1/rooms` | Create a room and host token |
| `PUT`, `DELETE` | `/v1/rooms/:room/guest` | Open (persistent or timed) or close guest admission |
| `POST` | `/v1/rooms/:room/sessions` | Issue a 30-second client or host tunnel ticket |
| `GET` | `/v1/rooms/:room/control` | Host control WebSocket |
| `GET` | `/v1/rooms/:room/tunnel` | Per-connection tunnel WebSocket |
| `POST` | `/v1/rooms/:room/peers` | Register a client reconnect-token hash |
| `DELETE` | `/v1/rooms/:room/peers/:fingerprint` | Revoke a client token |
| `GET` | `/c/:room` | Static invitation landing page |

The host control socket is authenticated with the room's random host token.
Tunnels require a single-use ticket. Client reconnect tokens are accepted only
while their SHA-256 hash remains registered in the room. New-client guest
admission stays reusable while open so one invitation can pair multiple
devices until the host rotates its pairing secret.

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
- Invitations are persistent until the host regenerates them. Rotation replaces
  the host-side pairing secret so old links stop pairing immediately;
  already-paired clients keep their reconnect-token hashes. Tunnel tickets
  expire after 30 seconds.
- If a saved room is rejected after redeployment or data loss, Sonar enters an
  explicit error state. **Reset Connection** creates a fresh room and requires
  clients to pair again.
- Revoking a client removes local mTLS trust first, closes existing relay
  tunnels, then best-effort deletes the Worker token.

The deployment password is optional. When absent, anyone who can reach
`POST /v1/rooms` can create a room; the inner mTLS boundary still protects file
access, but setting `CONNECT_HOST_SECRET` is recommended for public relays.
