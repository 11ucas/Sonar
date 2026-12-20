# Sonar static media CDN

`static/` is a Cloudflare Worker that serves the official website media from
Cloudflare R2 through the `https://static.mysonar.app` custom domain.

The Worker is bound to the existing `sonar-releases` R2 bucket and only reads
keys under the `website/` prefix. `Deploy Pages` uploads website media to
`website/media/` via `packaging/r2-publish.sh publish-media`, then builds the
site with content-versioned URLs such as
`https://static.mysonar.app/media/zh/hero.mp4?v=<hash>`.

Versioned URLs are cached in Cloudflare's edge cache (Cache API) for one year
with immutable headers; the Worker also answers Range and HEAD requests so
website videos can seek normally. Unversioned requests bypass the shared cache
and use a short revalidation TTL.

## Local development

```bash
cd static
npm ci
npm run dev
```

## Verification

```bash
npm run typecheck
npm test
npm run deploy:dry-run
```

## Deploy

`.github/workflows/deploy-static.yml` deploys the Worker on pushes to `main`
that change `static/**`, and can be run manually with `workflow_dispatch`.
It uses the existing repository secrets `CLOUDFLARE_API_TOKEN` and
`CLOUDFLARE_ACCOUNT_ID`. The route `static.mysonar.app` is declared in
`wrangler.jsonc` with `custom_domain: true`, so Wrangler creates the DNS record
and certificate on deploy.
