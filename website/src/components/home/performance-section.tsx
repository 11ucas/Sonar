import { Reveal } from "@/components/site/reveal";
import { getContent, type Lang } from "@/lib/content";

export function PerformanceSection({ lang }: { lang: Lang }) {
  const { performance } = getContent(lang);

  return (
    <section id="performance" className="performance" aria-labelledby="performance-title">
      <Reveal className="container">
        <div className="performance-copy">
          <h2 id="performance-title">{performance.title}</h2>
          <p>{performance.body}</p>
        </div>

        <div className="stats">
          {performance.stats.map((stat, index) => (
            <Reveal className="stat" key={stat.label} delay={index * 70}>
              <div className="stat-value">
                {stat.value}
                <span className="stat-unit">{stat.unit}</span>
              </div>
              <div className="stat-label">{stat.label}</div>
            </Reveal>
          ))}
        </div>

        <p className="performance-footnote">{performance.footnote}</p>
      </Reveal>
    </section>
  );
}
