import Link from "next/link";
import { ArrowUpRightIcon } from "@/components/site/icons";
import { ProductWindow } from "@/components/site/product-window";
import { Reveal } from "@/components/site/reveal";
import { assetUrl } from "@/lib/assets";
import { getContent, type Lang } from "@/lib/content";

export function WhatsNewSection({ lang }: { lang: Lang }) {
  const { whatsNew } = getContent(lang);

  return (
    <section className="section whats-new" aria-labelledby="whats-new-title">
      <div className="container">
        <Reveal className="section-head section-head-tight">
          <div>
            <p className="eyebrow">{whatsNew.eyebrow}</p>
            <h2 id="whats-new-title">{whatsNew.title}</h2>
          </div>
        </Reveal>

        <div className="extra-grid">
          {whatsNew.items.map((item, index) => {
            const external = item.href.startsWith("http");
            return (
              <Reveal as="article" key={item.title} className="extra-card" delay={index * 70}>
                <ProductWindow
                  src={assetUrl(lang, item.image)}
                  alt={item.alt}
                  className="extra-window"
                />
                <h3>{item.title}</h3>
                <p>{item.body}</p>
                {external ? (
                  <a className="text-link" href={item.href} target="_blank" rel="noopener noreferrer">
                    {item.linkLabel}
                    <ArrowUpRightIcon width={16} height={16} />
                  </a>
                ) : (
                  <Link className="text-link" href={item.href}>
                    {item.linkLabel}
                    <ArrowUpRightIcon width={16} height={16} />
                  </Link>
                )}
              </Reveal>
            );
          })}
        </div>
      </div>
    </section>
  );
}
