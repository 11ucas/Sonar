import { DownloadPanel } from "@/components/site/download-panel";
import { Reveal } from "@/components/site/reveal";
import { getContent, type Lang } from "@/lib/content";
import type { ReleaseSet } from "@/lib/releases";

interface DownloadSectionProps {
  lang: Lang;
  releaseSet: ReleaseSet;
}

export function DownloadSection({ lang, releaseSet }: DownloadSectionProps) {
  const { download } = getContent(lang);

  return (
    <section id="download" className="section download-section" aria-labelledby="download-title">
      <div className="container">
        <Reveal className="section-head section-head-tight">
          <div>
            <p className="eyebrow">{download.eyebrow}</p>
            <h2 id="download-title">{download.title}</h2>
          </div>
          <p className="section-intro">{download.body}</p>
        </Reveal>
        <Reveal delay={80}>
          <DownloadPanel copy={download} releaseSet={releaseSet} />
        </Reveal>
      </div>
    </section>
  );
}
