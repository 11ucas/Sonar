import type { Metadata } from "next";
import { getContent, type Lang } from "./content";
import { SITE_URL, routes } from "./site";

export function pageMetadata(lang: Lang, page: "home" | "mcp"): Metadata {
  const content = getContent(lang);
  const r = routes(lang);
  const home = page === "home";
  const title = home ? content.meta.title : content.mcp.metaTitle;
  const description = home ? content.meta.description : content.mcp.metaDescription;
  const canonical = home ? r.home : r.mcp;
  const zhPath = home ? "/" : "/mcp/";
  const enPath = home ? "/en/" : "/en/mcp/";
  const image = `${SITE_URL}${content.meta.ogImage}`;

  return {
    title: { absolute: title },
    description,
    alternates: {
      canonical,
      languages: {
        "zh-CN": zhPath,
        en: enPath,
        "x-default": zhPath,
      },
    },
    openGraph: {
      type: "website",
      url: canonical,
      siteName: "Sonar",
      title,
      description,
      locale: lang === "zh" ? "zh_CN" : "en_US",
      alternateLocale: lang === "zh" ? ["en_US"] : ["zh_CN"],
      images: [{ url: image, width: 1200, height: 630, alt: title }],
    },
    twitter: {
      card: "summary_large_image",
      title,
      description,
      images: [image],
    },
  };
}
