import { SiteShell } from "@/components/site/site-shell";
import { DownloadSection } from "./download-section";
import { FeatureStories } from "./feature-stories";
import { HeroSection } from "./hero-section";
import { PerformanceSection } from "./performance-section";
import type { Lang } from "@/lib/content";
import type { ReleaseSet } from "@/lib/releases";
import { routes } from "@/lib/site";

interface HomePageProps {
  lang: Lang;
  releaseSet: ReleaseSet;
}

export function HomePage({ lang, releaseSet }: HomePageProps) {
  const r = routes(lang);

  return (
    <SiteShell lang={lang} currentPage="home" alternateHref={r.alternateHome}>
      <HeroSection lang={lang} releaseSet={releaseSet} />
      <FeatureStories lang={lang} />
      <PerformanceSection lang={lang} />
      <DownloadSection lang={lang} releaseSet={releaseSet} />
    </SiteShell>
  );
}
