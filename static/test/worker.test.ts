import { SELF, env } from "cloudflare:test";
import { describe, expect, it } from "vitest";

const BASE = "https://static.test";
const decoder = new TextDecoder();

async function putMedia(key: string, body: Uint8Array | string, contentType: string) {
  await env.ASSETS.put(`website/media/${key}`, body, {
    httpMetadata: { contentType },
  });
}

async function bodyText(response: Response): Promise<string> {
  return decoder.decode(await response.arrayBuffer());
}

describe("Sonar static hosting worker", () => {
  it("serves a health check", async () => {
    const res = await SELF.fetch(`${BASE}/healthz`);
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({ ok: true });
  });

  it("serves versioned media with immutable headers and caches it at the edge", async () => {
    await putMedia("zh/hero.mp4", "0123456789", "video/mp4");
    const res = await SELF.fetch(`${BASE}/media/zh/hero.mp4?v=abc123`);
    expect(res.status).toBe(200);
    expect(res.headers.get("content-type")).toBe("video/mp4");
    expect(res.headers.get("cache-control")).toBe("public, max-age=31536000, immutable");
    expect(res.headers.get("accept-ranges")).toBe("bytes");
    expect(res.headers.get("content-length")).toBe("10");
    expect(await bodyText(res)).toBe("0123456789");

    // A repeated request is served from the edge cache even if R2 no longer has the object.
    await env.ASSETS.delete("website/media/zh/hero.mp4");
    const cached = await SELF.fetch(`${BASE}/media/zh/hero.mp4?v=abc123`);
    expect(cached.status).toBe(200);
    expect(cached.headers.get("cache-control")).toBe("public, max-age=31536000, immutable");
    expect(await bodyText(cached)).toBe("0123456789");
  });

  it("supports range requests for video seeking from cache", async () => {
    await putMedia("zh/range.mp4", "abcdefghij", "video/mp4");
    const res = await SELF.fetch(`${BASE}/media/zh/range.mp4?v=r1`, {
      headers: { Range: "bytes=2-5" },
    });
    expect(res.status).toBe(206);
    expect(res.headers.get("content-range")).toBe("bytes 2-5/10");
    expect(res.headers.get("content-length")).toBe("4");
    expect(await bodyText(res)).toBe("cdef");

    const suffix = await SELF.fetch(`${BASE}/media/zh/range.mp4?v=r1`, {
      headers: { Range: "bytes=-3" },
    });
    expect(suffix.status).toBe(206);
    expect(suffix.headers.get("content-range")).toBe("bytes 7-9/10");
    expect(await bodyText(suffix)).toBe("hij");

    const open = await SELF.fetch(`${BASE}/media/zh/range.mp4?v=r1`, {
      headers: { Range: "bytes=8-" },
    });
    expect(open.status).toBe(206);
    expect(await bodyText(open)).toBe("ij");

    const invalid = await SELF.fetch(`${BASE}/media/zh/range.mp4?v=r1`, {
      headers: { Range: "bytes=99-100" },
    });
    expect(invalid.status).toBe(416);
    expect(invalid.headers.get("content-range")).toBe("bytes */10");
  });

  it("handles HEAD requests without a body", async () => {
    await putMedia("en/hero-poster.jpg", "poster-bytes", "image/jpeg");
    const res = await SELF.fetch(`${BASE}/media/en/hero-poster.jpg?v=h1`, { method: "HEAD" });
    expect(res.status).toBe(200);
    expect(res.headers.get("content-length")).toBe("12");
    expect(res.headers.get("content-type")).toBe("image/jpeg");
    expect(await bodyText(res)).toBe("");
  });

  it("falls back to extension content types for unversioned requests", async () => {
    await env.ASSETS.put("website/media/zh/01-platforms.png", "png");
    const res = await SELF.fetch(`${BASE}/media/zh/01-platforms.png`);
    expect(res.status).toBe(200);
    expect(res.headers.get("content-type")).toBe("image/png");
    expect(res.headers.get("cache-control")).toBe("public, max-age=300, must-revalidate");
    expect(await bodyText(res)).toBe("png");
  });

  it("rejects unknown paths, traversal attempts, and unsupported methods", async () => {
    expect((await SELF.fetch(`${BASE}/media/zh/missing.png?v=1`)).status).toBe(404);
    expect((await SELF.fetch(`${BASE}/alpha/alphas.json`)).status).toBe(404);
    expect((await SELF.fetch(`${BASE}/media/zh/..%2Fsecret.png`)).status).toBe(404);
    expect((await SELF.fetch(`${BASE}/media/zh/hero.mp4`, { method: "POST" })).status).toBe(405);
  });
});
