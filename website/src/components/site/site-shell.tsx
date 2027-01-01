import type { ReactNode } from "react";
import { Footer } from "./footer";
import { Navbar } from "./navbar";
import { getContent, type Lang } from "@/lib/content";
import { routes } from "@/lib/site";

interface SiteShellProps {
  lang: Lang;
  currentPage: "home" | "mcp" | null;
  alternateHref: string;
  children: ReactNode;
}

export function SiteShell({ lang, currentPage, alternateHref, children }: SiteShellProps) {
  const content = getContent(lang);
  const r = routes(lang);
  const alternateLang = lang === "zh" ? "en" : "zh";

  return (
    <>
      <a className="skip-link" href="#main">
        {content.skipToContent}
      </a>
      <Navbar
        nav={content.nav}
        homePath={r.home}
        mcpPath={r.mcp}
        alternateHref={alternateHref}
        alternateLang={alternateLang}
        currentPage={currentPage}
      />
      <main id="main">{children}</main>
      <Footer footer={content.footer} homePath={r.home} onHome={currentPage === "home"} />
    </>
  );
}
