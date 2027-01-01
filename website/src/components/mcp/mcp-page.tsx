import { CopyButton } from "@/components/site/copy-button";
import { Footer } from "@/components/site/footer";
import { ArrowUpRightIcon } from "@/components/site/icons";
import { Navbar } from "@/components/site/navbar";
import { ProductWindow } from "@/components/site/product-window";
import { Reveal } from "@/components/site/reveal";
import { assetUrl } from "@/lib/assets";
import { getContent, type Lang } from "@/lib/content";
import { MCP_DOCS_URL, routes } from "@/lib/site";

export function McpPage({ lang }: { lang: Lang }) {
  const content = getContent(lang);
  const { mcp, nav, footer } = content;
  const r = routes(lang);
  const alternateLang = lang === "zh" ? "en" : "zh";

  return (
    <>
      <a className="skip-link" href="#main">
        {content.skipToContent}
      </a>
      <Navbar
        nav={nav}
        homePath={r.home}
        mcpPath={r.mcp}
        alternateHref={r.alternateMcp}
        alternateLang={alternateLang}
        onHome={false}
      />
      <main id="main">
        <section className="mcp-hero" id="top" aria-labelledby="mcp-title">
          <div className="container">
            <Reveal className="mcp-hero-copy">
              <p className="eyebrow">{mcp.eyebrow}</p>
              <h1 id="mcp-title">{mcp.title}</h1>
              <p className="mcp-lead">{mcp.body}</p>
              <div className="mcp-actions">
                <a
                  className="button button-primary"
                  href={MCP_DOCS_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {mcp.docsCta}
                  <ArrowUpRightIcon width={17} height={17} />
                </a>
              </div>
              <div className="mcp-clients">
                <span>{mcp.clientsLabel}</span>
                <ul>
                  {mcp.clients.map((client) => (
                    <li key={client}>{client}</li>
                  ))}
                </ul>
              </div>
            </Reveal>
            <Reveal className="mcp-window" delay={120}>
              <ProductWindow src={assetUrl(lang, "mcp")} alt={mcp.imageAlt} priority />
            </Reveal>
          </div>
        </section>

        <section className="section mcp-steps" aria-labelledby="mcp-steps-title">
          <div className="container">
            <Reveal className="section-head section-head-tight">
              <h2 id="mcp-steps-title">{mcp.stepsTitle}</h2>
              <p className="section-intro">{mcp.stepsIntro}</p>
            </Reveal>
            <ol className="mcp-step-grid">
              {mcp.steps.map((step, index) => (
                <Reveal as="li" key={step.title} className="mcp-step" delay={index * 70}>
                  <span className="mcp-step-number">0{index + 1}</span>
                  <h3>{step.title}</h3>
                  <p>{step.body}</p>
                </Reveal>
              ))}
            </ol>
          </div>
        </section>

        <section className="section mcp-security" aria-labelledby="mcp-security-title">
          <div className="container">
            <Reveal className="section-head section-head-tight">
              <div>
                <p className="eyebrow">Security</p>
                <h2 id="mcp-security-title">{mcp.securityTitle}</h2>
              </div>
              <p className="section-intro">{mcp.securityIntro}</p>
            </Reveal>
            <div className="security-grid">
              {mcp.security.map((item, index) => (
                <Reveal key={item.title} className="security-item" delay={(index % 3) * 60}>
                  <h3>{item.title}</h3>
                  <p>{item.body}</p>
                </Reveal>
              ))}
            </div>
          </div>
        </section>

        <section className="section mcp-tools" aria-labelledby="mcp-tools-title">
          <div className="container mcp-tools-grid">
            <Reveal className="mcp-tools-copy">
              <p className="eyebrow">MCP</p>
              <h2 id="mcp-tools-title">{mcp.toolsTitle}</h2>
              <p className="section-intro">{mcp.toolsIntro}</p>
            </Reveal>
            <div className="mcp-tools-right">
              <Reveal as="ul" className="tool-list" delay={60}>
                {mcp.tools.map((tool) => (
                  <li key={tool.name}>
                    <code>{tool.name}</code>
                    <span>{tool.description}</span>
                  </li>
                ))}
              </Reveal>
              <Reveal className="mcp-command" delay={120}>
                <p className="field-label">{mcp.commandTitle}</p>
                <div className="command-box">
                  <code>{mcp.command}</code>
                  <CopyButton text={mcp.command} label={mcp.copy} copiedLabel={mcp.copied} />
                </div>
                <p className="command-note">{mcp.commandNote}</p>
              </Reveal>
            </div>
          </div>
        </section>
      </main>
      <Footer footer={footer} homePath={r.home} onHome={false} />
    </>
  );
}
