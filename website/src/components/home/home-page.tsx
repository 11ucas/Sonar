import { Footer } from "@/components/site/footer";
import { Navbar } from "@/components/site/navbar";
import { DownloadSection } from "./download-section";
import { FeatureStories } from "./feature-stories";
import { HeroSection } from "./hero-section";
import { PerformanceSection } from "./performance-section";
import { WhatsNewSection } from "./whats-new-section";
import { getContent, type Lang } from "@/lib/content";
import type { ReleaseSet } from "@/lib/releases";
import { routes } from "@/lib/site";

interface HomePageProps {
  lang: Lang;
  releaseSet: ReleaseSet;
}

export function HomePage({ lang, releaseSet }: HomePageProps) {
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
        alternateHref={r.alternateHome}
        alternateLang={alternateLang}
        onHome
      />
      <main id="main">
        <HeroSection lang={lang} releaseSet={releaseSet} />
        <FeatureStories lang={lang} />
        <WhatsNewSection lang={lang} />
        <PerformanceSection lang={lang} />
        <DownloadSection lang={lang} releaseSet={releaseSet} />
      </main>
      <Footer footer={content.footer} homePath={r.home} onHome />
    </>
  );
}
