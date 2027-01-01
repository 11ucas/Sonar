import { Reveal } from "@/components/site/reveal";
import { getContent, type Lang } from "@/lib/content";

export function PerformanceSection({ lang }: { lang: Lang }) {
  const { performance } = getContent(lang);

  return (
    <section id="performance" className="performance" aria-labelledby="performance-title">
      <Reveal className="container performance-stage">
        <div className="performance-ripple" aria-hidden="true">
          <svg viewBox="0 0 600 600" fill="none">
            <circle className="ripple-ring ripple-ring-1" cx="300" cy="300" r="54" />
            <circle className="ripple-ring ripple-ring-2" cx="300" cy="300" r="112" />
            <circle className="ripple-ring ripple-ring-3" cx="300" cy="300" r="176" />
            <circle className="ripple-ring ripple-ring-4" cx="300" cy="300" r="246" />
            <circle className="ripple-ring ripple-ring-5" cx="300" cy="300" r="300" />
          </svg>
        </div>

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
