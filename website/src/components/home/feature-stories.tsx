import Link from "next/link";
import { Reveal } from "@/components/site/reveal";
import { ProductWindow } from "@/components/site/product-window";
import { assetUrl } from "@/lib/assets";
import { getContent, type Lang } from "@/lib/content";
import { cx } from "@/lib/utils";

export function FeatureStories({ lang }: { lang: Lang }) {
  const { features } = getContent(lang);

  return (
    <section id="features" className="section features" aria-labelledby="features-title">
      <div className="container">
        <Reveal className="section-head">
          <h2 id="features-title">{features.title}</h2>
          <p className="section-intro">{features.intro}</p>
        </Reveal>

        <div className="stories">
          {features.items.map((story, index) => (
            <article key={story.index} className={cx("story", index % 2 === 1 && "is-reverse")}>
              <Reveal className="story-copy">
                <p className="story-index">
                  <span className="story-number">{story.index}</span>
                  <span>{story.kicker}</span>
                </p>
                <h3>{story.title}</h3>
                <p className="story-body">{story.body}</p>
                <ul className="story-tags">
                  {story.tags.map((tag) => (
                    <li key={tag}>{tag}</li>
                  ))}
                </ul>
              </Reveal>
              <Reveal className="story-media" delay={90}>
                <ProductWindow
                  src={assetUrl(lang, story.image)}
                  alt={story.alt}
                  caption={story.caption}
                />
              </Reveal>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
