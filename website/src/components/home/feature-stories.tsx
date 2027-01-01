import { Reveal } from "@/components/site/reveal";
import { ProductVideo } from "@/components/site/product-video";
import { videoAsset } from "@/lib/assets";
import { getContent, type Lang } from "@/lib/content";
import { cx } from "@/lib/utils";

export function FeatureStories({ lang }: { lang: Lang }) {
  const { features, video } = getContent(lang);

  return (
    <section id="features" className="section features" aria-labelledby="features-title">
      <div className="container">
        <Reveal className="section-head">
          <h2 id="features-title">{features.title}</h2>
          <p className="section-intro">{features.intro}</p>
        </Reveal>

        <div className="stories">
          {features.items.map((story, index) => {
            const media = videoAsset(lang, story.video);
            return (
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
                  <ProductVideo
                    {...media}
                    alt={story.alt}
                    caption={story.caption}
                    labels={video}
                  />
                </Reveal>
              </article>
            );
          })}
        </div>
      </div>
    </section>
  );
}
