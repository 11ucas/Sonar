const KEY_PREFIX = "website";
const MEDIA_PATH = /^\/media\/(?:zh|en)\/[A-Za-z0-9][A-Za-z0-9._-]*$/;
const VERSION_PATTERN = /^[A-Za-z0-9_-]{1,80}$/;
const IMMUTABLE_CACHE_CONTROL = "public, max-age=31536000, immutable";
const REVALIDATE_CACHE_CONTROL = "public, max-age=300, must-revalidate";

const MIME_TYPES: Record<string, string> = {
  avif: "image/avif",
  css: "text/css; charset=utf-8",
  gif: "image/gif",
  ico: "image/x-icon",
  jpeg: "image/jpeg",
  jpg: "image/jpeg",
  js: "text/javascript; charset=utf-8",
  json: "application/json",
  mjs: "text/javascript; charset=utf-8",
  mp4: "video/mp4",
  png: "image/png",
  svg: "image/svg+xml",
  txt: "text/plain; charset=utf-8",
  webm: "video/webm",
  webp: "image/webp",
};

type ParsedRange = { start: number; end: number } | "invalid";
type EdgeCache = {
  match(request: RequestInfo | URL): Promise<Response | undefined>;
  put(request: RequestInfo | URL, response: Response): Promise<void>;
};

function contentTypeFor(pathname: string): string {
  const dot = pathname.lastIndexOf(".");
  if (dot === -1) return "application/octet-stream";
  return MIME_TYPES[pathname.slice(dot + 1).toLowerCase()] ?? "application/octet-stream";
}

function parseRange(header: string, size: number): ParsedRange {
  const match = /^bytes=(\d*)-(\d*)$/.exec(header.trim());
  if (!match || size <= 0) return "invalid";
  const [, rawStart, rawEnd] = match;
  if (rawStart === "" && rawEnd === "") return "invalid";

  if (rawStart === "") {
    const suffix = Number(rawEnd);
    if (!Number.isSafeInteger(suffix) || suffix <= 0) return "invalid";
    return { start: Math.max(0, size - suffix), end: size - 1 };
  }

  const start = Number(rawStart);
  const end = rawEnd === "" ? size - 1 : Number(rawEnd);
  if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end)) return "invalid";
  if (start >= size || start > end) return "invalid";
  return { start, end: Math.min(end, size - 1) };
}

function baseHeaders(object: R2ObjectBody, pathname: string, versioned: boolean): Headers {
  const headers = new Headers();
  headers.set("content-type", object.httpMetadata?.contentType || contentTypeFor(pathname));
  headers.set("content-length", String(object.size));
  headers.set("accept-ranges", "bytes");
  headers.set("cache-control", versioned ? IMMUTABLE_CACHE_CONTROL : REVALIDATE_CACHE_CONTROL);
  headers.set("access-control-allow-origin", "*");
  headers.set("x-content-type-options", "nosniff");
  if (object.httpEtag) headers.set("etag", object.httpEtag);
  if (object.uploaded) headers.set("last-modified", object.uploaded.toUTCString());
  return headers;
}

function methodNotAllowed(): Response {
  return new Response("Method not allowed", {
    status: 405,
    headers: { allow: "GET, HEAD", "cache-control": "no-store" },
  });
}

function notFound(): Response {
  return new Response("Not found", {
    status: 404,
    headers: { "cache-control": "no-store" },
  });
}

function badGateway(): Response {
  return new Response("Bad gateway", {
    status: 502,
    headers: { "cache-control": "no-store" },
  });
}

export default {
  async fetch(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/healthz") {
      if (request.method !== "GET" && request.method !== "HEAD") return methodNotAllowed();
      return Response.json({ ok: true });
    }
    if (request.method !== "GET" && request.method !== "HEAD") return methodNotAllowed();
    if (!MEDIA_PATH.test(url.pathname)) return notFound();

    const version = url.searchParams.get("v");
    const versioned = version !== null && VERSION_PATTERN.test(version);
    const cache = (caches as unknown as { default: EdgeCache }).default;
    const cacheKey = new Request(
      `${url.origin}${url.pathname}${versioned ? `?v=${version}` : ""}`,
      { method: "GET" },
    );

    let full: Response | undefined;
    if (versioned) {
      full = await cache.match(cacheKey);
    }

    if (!full) {
      let object: R2ObjectBody | null;
      try {
        object = await env.ASSETS.get(`${KEY_PREFIX}${url.pathname}`);
      } catch {
        return badGateway();
      }
      if (!object) return notFound();

      full = new Response(object.body, {
        status: 200,
        headers: baseHeaders(object, url.pathname, versioned),
      });
      if (versioned) {
        ctx.waitUntil(cache.put(cacheKey, full.clone()));
      }
    }

    const rangeHeader = request.headers.get("range");
    if (rangeHeader) {
      const size = Number(full.headers.get("content-length") ?? "0");
      const range = parseRange(rangeHeader, size);
      if (range === "invalid") {
        return new Response(null, {
          status: 416,
          headers: {
            "accept-ranges": "bytes",
            "cache-control": "no-store",
            "content-range": `bytes */${size}`,
          },
        });
      }

      const buffer = await full.arrayBuffer();
      const chunk = buffer.slice(range.start, range.end + 1);
      const headers = new Headers(full.headers);
      headers.set("content-range", `bytes ${range.start}-${range.end}/${size}`);
      headers.set("content-length", String(chunk.byteLength));
      return new Response(request.method === "HEAD" ? null : chunk, { status: 206, headers });
    }

    if (request.method === "HEAD") {
      return new Response(null, { status: 200, headers: full.headers });
    }
    return full;
  },
} satisfies ExportedHandler<Env>;
