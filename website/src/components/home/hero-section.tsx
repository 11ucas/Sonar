import { HeroDownload } from "@/components/site/hero-download";
import { ArrowDownIcon } from "@/components/site/icons";
import { ProductVideo } from "@/components/site/product-video";
import { videoAsset } from "@/lib/assets";
import { getContent, type Lang } from "@/lib/content";
import type { ReleaseSet } from "@/lib/releases";
import { assetPath } from "@/lib/utils";

interface HeroSectionProps {
  lang: Lang;
  releaseSet: ReleaseSet;
}

export function HeroSection({ lang, releaseSet }: HeroSectionProps) {
  const { hero, video } = getContent(lang);
  const media = videoAsset(lang, "hero");

  return (
    <section className="hero" id="top" aria-labelledby="hero-title">
      <div className="container">
        <div className="hero-grid">
          <div className="hero-lead">
            <p className="hero-eyebrow hero-enter hero-enter-1">
              <img src={assetPath("/favicon.svg")} alt="" width={44} height={44} />
              <span>{hero.eyebrow}</span>
            </p>
            <h1 id="hero-title" className="hero-title">
              {hero.titleLines.map((line, index) => (
                <span className="line-mask" key={line}>
                  <span className={`line-inner line-${index + 1}`}>{line}</span>
                </span>
              ))}
            </h1>
          </div>

          <div className="hero-aside">
            <p className="hero-body hero-enter hero-enter-2">{hero.body}</p>
            <div className="hero-actions hero-enter hero-enter-3">
              <HeroDownload
                releaseSet={releaseSet}
                fallbackLabel={hero.download}
                labels={hero.downloadFor}
              />
              <a className="hero-secondary" href="#performance">
                {hero.secondary}
                <ArrowDownIcon width={17} height={17} />
              </a>
            </div>
            <ul className="hero-meta hero-enter hero-enter-4">
              {hero.meta.map((item) => (
                <li key={item}>{item}</li>
              ))}
            </ul>
          </div>
        </div>

        <div className="hero-window">
          <ProductVideo {...media} alt={hero.imageAlt} labels={video} priority />
        </div>
      </div>
    </section>
  );
}
