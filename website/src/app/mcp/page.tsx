"use client";

import { useEffect, useState, type ReactNode } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, Check, Download, ShieldCheck } from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import { MonoTag, SectionHeader, SiteContainer } from "@/components/site/architectural";
import { CommandBar, CopyButton } from "@/components/site/copy-command";
import { QuickJump } from "@/components/site/quick-jump";
import { useSite } from "@/components/site/site-provider";
import { mcpCopyByLang } from "@/lib/mcp";
import { MCP_DOCS_URL } from "@/lib/site";
import { assetPath, cn } from "@/lib/utils";

function InlineCommand({
  command,
  copyLabel,
  copiedLabel,
  failedLabel,
}: {
  command: string;
  copyLabel: string;
  copiedLabel: string;
  failedLabel: string;
}) {
  return (
    <div className="flex items-start gap-2 rounded-lg border border-border/80 bg-background/70 px-3 py-2.5">
      <span className="select-none font-mono text-[10px] text-muted-foreground/55">$</span>
      <code className="min-w-0 flex-1 whitespace-pre-wrap break-all font-mono text-[10px] leading-5 text-foreground">
        {command}
      </code>
      <CopyButton
        text={command}
        copyLabel={copyLabel}
        copiedLabel={copiedLabel}
        failedLabel={failedLabel}
        compact
      />
    </div>
  );
}

function CodeBlock({
  label,
  code,
  copyLabel,
  copiedLabel,
  failedLabel,
}: {
  label: string;
  code: string;
  copyLabel: string;
  copiedLabel: string;
  failedLabel: string;
}) {
  return (
    <div className="overflow-hidden rounded-xl border border-white/10 bg-[#070707]">
      <div className="flex items-center justify-between border-b border-white/10 px-3 py-2">
        <span className="font-mono text-[9px] uppercase tracking-[0.12em] text-zinc-500">
          {label}
        </span>
        <CopyButton
          text={code}
          copyLabel={copyLabel}
          copiedLabel={copiedLabel}
          failedLabel={failedLabel}
          compact
          className="border-white/15 bg-black text-zinc-400 hover:border-white/35 hover:text-white"
        />
      </div>
      <pre className="max-h-[320px] overflow-auto p-3 font-mono text-[10px] leading-5 text-zinc-300">
        <code>{code}</code>
      </pre>
    </div>
  );
}

function ManualSection({
  id,
  eyebrow,
  title,
  description,
  children,
}: {
  id: string;
  eyebrow: string;
  title: string;
  description: string;
  children: ReactNode;
}) {
  return (
    <section id={id} className="scroll-mt-28 border-b border-border/70 py-16 sm:py-20">
      <SiteContainer>
        <SectionHeader eyebrow={eyebrow} title={title} description={description} />
        <div className="mt-8">{children}</div>
      </SiteContainer>
    </section>
  );
}

export default function MCPPage() {
  const { lang, t } = useSite();
  const copy = mcpCopyByLang[lang];
  const home = assetPath("/");
  const [activeAnchor, setActiveAnchor] = useState(copy.anchors[0]?.id ?? "setup");
  const copyLabels = {
    copyLabel: t.common.copy,
    copiedLabel: t.common.copied,
    failedLabel: t.common.copyFailed,
  };

  useEffect(() => {
    setActiveAnchor(copy.anchors[0]?.id ?? "setup");
  }, [copy.anchors]);

  useEffect(() => {
    const sections = copy.anchors
      .map((anchor) => document.getElementById(anchor.id))
      .filter((section): section is HTMLElement => Boolean(section));
    if (!sections.length || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort((left, right) => left.boundingClientRect.top - right.boundingClientRect.top);
        if (visible[0]) setActiveAnchor(visible[0].target.id);
      },
      { rootMargin: "-22% 0px -66% 0px", threshold: [0, 1] },
    );
    sections.forEach((section) => observer.observe(section));
    return () => observer.disconnect();
  }, [copy.anchors]);

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="border-b border-border/70">
          <SiteContainer className="py-10 sm:py-14 lg:py-16">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <Link
                href={home}
                className="inline-flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground transition-colors hover:text-foreground"
              >
                <ArrowLeft className="h-3.5 w-3.5" />
                {copy.backHome}
              </Link>
              <div className="flex flex-wrap items-center gap-2">
                <MonoTag>LOCAL IPC</MonoTag>
                <MonoTag tone="muted">DEFAULT OFF</MonoTag>
                <MonoTag tone="muted">AUDIT ON</MonoTag>
              </div>
            </div>

            <div className="mt-9 grid gap-8 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,0.9fr)] lg:items-end">
              <div>
                <div className="mono-label text-muted-foreground">{copy.eyebrow}</div>
                <h1 className="mt-5 max-w-4xl text-balance text-[2.45rem] font-semibold leading-[0.98] tracking-[-0.06em] sm:text-5xl lg:text-[3.85rem]">
                  {copy.title}
                </h1>
              </div>
              <div>
                <p className="text-balance text-[15px] leading-7 text-muted-foreground sm:text-base">
                  {copy.subtitle}
                </p>
                <div className="mt-5 flex flex-wrap gap-2.5">
                  <Button asChild size="sm">
                    <a href={MCP_DOCS_URL} target="_blank" rel="noopener noreferrer">
                      {copy.primaryCta}
                      <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
                    </a>
                  </Button>
                  <Button asChild variant="secondary" size="sm">
                    <Link href={home}>
                      <ArrowLeft className="mr-1.5 h-3.5 w-3.5" />
                      {copy.secondaryCta}
                    </Link>
                  </Button>
                </div>
              </div>
            </div>

            <div className="mt-9 max-w-3xl">
              <CommandBar
                label={copy.quickLabel}
                command={copy.quickCommand}
                note={copy.quickNote}
                {...copyLabels}
              />
            </div>

            <div className="mt-9 grid grid-cols-2 border-l border-t border-border/70 lg:grid-cols-4">
              {copy.specStrip.map((spec) => (
                <div key={spec.label} className="border-b border-r border-border/70 p-4 sm:p-5">
                  <div className="mono-label text-muted-foreground">{spec.label}</div>
                  <div className="mt-2 font-mono text-[11px] leading-5 text-foreground sm:text-xs">
                    {spec.value}
                  </div>
                </div>
              ))}
            </div>
          </SiteContainer>
        </section>

        <div className="sticky top-[57px] z-30 border-b border-border/70 bg-background/88 backdrop-blur-xl">
          <SiteContainer>
            <nav
              aria-label={lang === "zh" ? "页内快捷导航" : "On-page navigation"}
              className="flex items-center gap-1 overflow-x-auto py-2.5 no-scrollbar"
            >
              <span className="mono-label mr-2 hidden shrink-0 text-muted-foreground xl:inline">
                ON THIS PAGE
              </span>
              {copy.anchors.map((anchor) => {
                const active = anchor.id === activeAnchor;
                return (
                  <a
                    key={anchor.id}
                    href={`#${anchor.id}`}
                    className={cn(
                      "shrink-0 rounded-full px-3 py-1.5 text-xs transition-colors",
                      active
                        ? "bg-foreground text-background"
                        : "text-muted-foreground hover:bg-muted hover:text-foreground",
                    )}
                  >
                    {anchor.label}
                  </a>
                );
              })}
            </nav>
          </SiteContainer>
        </div>

        <ManualSection
          id={copy.setup.id}
          eyebrow={copy.setup.eyebrow}
          title={copy.setup.title}
          description={copy.setup.description}
        >
          <div className="grid border-l border-t border-border/70 md:grid-cols-3">
            {copy.setup.steps.map((step) => (
              <div key={step.code} className="border-b border-r border-border/70 bg-card/15 p-5 sm:p-6">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-[10px] text-muted-foreground/65">{step.code}</span>
                  <span className="h-1.5 w-1.5 rounded-full bg-foreground/45" />
                </div>
                <h3 className="mt-5 text-lg font-semibold tracking-[-0.02em]">{step.title}</h3>
                <p className="mt-2 text-sm leading-6 text-muted-foreground">{step.description}</p>
                {step.command ? (
                  <div className="mt-5">
                    <InlineCommand command={step.command} {...copyLabels} />
                  </div>
                ) : null}
              </div>
            ))}
          </div>
        </ManualSection>

        <ManualSection
          id={copy.lifecycle.id}
          eyebrow={copy.lifecycle.eyebrow}
          title={copy.lifecycle.title}
          description={copy.lifecycle.description}
        >
          <div className="grid border-l border-t border-border/70 md:grid-cols-3">
            {copy.lifecycle.modes.map((mode, index) => (
              <div
                key={mode.value}
                className="flex flex-col border-b border-r border-border/70 bg-card/15 p-5 sm:p-6"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <code className="rounded-md border border-border/80 bg-background px-2 py-1 font-mono text-[10px]">
                    --when-closed={mode.value}
                  </code>
                  {index === 0 ? <MonoTag tone="inverse">DEFAULT</MonoTag> : null}
                </div>
                <h3 className="mt-5 text-lg font-semibold tracking-[-0.02em]">{mode.title}</h3>
                <p className="mt-2 text-sm leading-6 text-muted-foreground">{mode.description}</p>
                <div className="mt-auto border-t border-border/70 pt-4 text-[11px] leading-5 text-muted-foreground">
                  <span className="mono-label mr-2 text-foreground/70">{copy.lifecycle.bestForLabel}</span>
                  {mode.bestFor}
                </div>
              </div>
            ))}
          </div>
          <p className="mt-5 border-l-2 border-border pl-4 text-xs leading-6 text-muted-foreground">
            {copy.lifecycle.note}
          </p>
        </ManualSection>

        <ManualSection
          id={copy.clients.id}
          eyebrow={copy.clients.eyebrow}
          title={copy.clients.title}
          description={copy.clients.description}
        >
          <div className="grid gap-4 lg:grid-cols-2">
            {copy.clients.configs.map((config, index) => (
              <article
                key={config.id}
                className={cn(
                  "flex min-w-0 flex-col rounded-2xl border border-border/80 bg-card/25 p-5",
                  config.id === "generic" && "lg:col-span-2",
                )}
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="flex items-baseline gap-3">
                    <span className="font-mono text-[10px] text-muted-foreground/60">
                      0{index + 1}
                    </span>
                    <h3 className="text-lg font-semibold tracking-[-0.02em]">{config.name}</h3>
                  </div>
                  <MonoTag tone="muted">{config.mode}</MonoTag>
                </div>

                <div className="mt-4">
                  <div className="mono-label text-muted-foreground">{copy.clients.targetLabel}</div>
                  <div className="mt-2 whitespace-pre-line break-all rounded-lg border border-border/70 bg-background/60 px-3 py-2 font-mono text-[10px] leading-5 text-foreground/85">
                    {config.target}
                  </div>
                </div>

                {config.command ? (
                  <div className="mt-4">
                    <div className="mono-label text-muted-foreground">
                      {copy.clients.commandLabel}
                    </div>
                    <div className="mt-2">
                      <InlineCommand command={config.command} {...copyLabels} />
                    </div>
                  </div>
                ) : null}

                <div className="mt-4">
                  <div className="mono-label text-muted-foreground">{copy.clients.configLabel}</div>
                  <div className="mt-2">
                    <CodeBlock label={config.mode} code={config.config} {...copyLabels} />
                  </div>
                </div>

                <p className="mt-3 text-[11px] leading-5 text-muted-foreground">{config.note}</p>
              </article>
            ))}
          </div>
        </ManualSection>

        <ManualSection
          id={copy.tools.id}
          eyebrow={copy.tools.eyebrow}
          title={copy.tools.title}
          description={copy.tools.description}
        >
          <div className="overflow-hidden rounded-2xl border border-border/80">
            <div className="divide-y divide-border/70">
              {copy.tools.items.map((tool) => (
                <div
                  key={tool.name}
                  className="grid gap-2 px-4 py-4 md:grid-cols-[minmax(0,0.35fr)_minmax(0,0.28fr)_minmax(0,1.17fr)] md:gap-5 md:px-5"
                >
                  <code className="break-all font-mono text-[11px] text-foreground">{tool.name}</code>
                  <div className="text-xs font-medium text-foreground">{tool.title}</div>
                  <p className="text-xs leading-6 text-muted-foreground">{tool.description}</p>
                </div>
              ))}
            </div>
          </div>
        </ManualSection>

        <ManualSection
          id={copy.resources.id}
          eyebrow={copy.resources.eyebrow}
          title={copy.resources.title}
          description={copy.resources.description}
        >
          <div className="overflow-hidden rounded-2xl border border-border/80">
            <div className="divide-y divide-border/70">
              {copy.resources.items.map((resource) => (
                <div
                  key={resource.uri}
                  className="grid gap-2 px-4 py-4 md:grid-cols-[minmax(0,0.38fr)_minmax(0,0.25fr)_minmax(0,1.17fr)] md:gap-5 md:px-5"
                >
                  <code className="break-all font-mono text-[11px] text-foreground">
                    {resource.uri}
                  </code>
                  <div className="text-xs font-medium text-foreground">{resource.title}</div>
                  <p className="text-xs leading-6 text-muted-foreground">{resource.description}</p>
                </div>
              ))}
            </div>
          </div>
        </ManualSection>

        <ManualSection
          id={copy.security.id}
          eyebrow={copy.security.eyebrow}
          title={copy.security.title}
          description={copy.security.description}
        >
          <div className="grid gap-8 lg:grid-cols-[0.92fr_1.08fr] lg:gap-12">
            <div>
              <div className="mono-label text-muted-foreground">{copy.security.categoriesLabel}</div>
              <div className="mt-4 border-t border-border/70">
                {copy.security.categories.map((category, index) => (
                  <div
                    key={category}
                    className="flex gap-3 border-b border-border/70 py-3.5 text-xs leading-5"
                  >
                    <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full border border-border/80 font-mono text-[9px] text-muted-foreground">
                      {index + 1}
                    </span>
                    <span className="text-foreground/85">{category}</span>
                  </div>
                ))}
              </div>
            </div>

            <div>
              <div className="flex items-center gap-2">
                <ShieldCheck className="h-4 w-4" />
                <span className="mono-label text-muted-foreground">{copy.security.modelLabel}</span>
              </div>
              <div className="mt-4 space-y-2.5">
                {copy.security.modelSteps.map((step) => (
                  <div
                    key={step}
                    className="flex gap-3 rounded-lg border border-border/70 bg-card/20 px-3.5 py-3 font-mono text-[10px] leading-5 text-muted-foreground"
                  >
                    <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-foreground" />
                    <span>{step}</span>
                  </div>
                ))}
              </div>
            </div>
          </div>

          <div className="mt-8 grid gap-6 border-t border-border/70 pt-8 md:grid-cols-3">
            {copy.security.points.map((point) => (
              <div key={point.title}>
                <h3 className="text-sm font-semibold">{point.title}</h3>
                <p className="mt-2 text-xs leading-6 text-muted-foreground">{point.description}</p>
              </div>
            ))}
          </div>
          <p className="mt-6 border-l-2 border-border pl-4 text-xs leading-6 text-muted-foreground">
            {copy.security.auditNote}
          </p>
        </ManualSection>

        <section className="py-16 sm:py-20">
          <SiteContainer>
            <div className="flex flex-col items-start justify-between gap-6 rounded-2xl border border-border/80 bg-card/25 p-6 sm:p-8 md:flex-row md:items-center">
              <div className="max-w-2xl">
                <h2 className="text-balance text-2xl font-semibold leading-tight tracking-[-0.035em] sm:text-3xl">
                  {copy.footerCta.title}
                </h2>
                <p className="mt-3 text-sm leading-6 text-muted-foreground">
                  {copy.footerCta.description}
                </p>
              </div>
              <div className="flex flex-wrap gap-2.5">
                <Button asChild>
                  <Link href={`${home}#install`}>
                    <Download className="mr-1.5 h-4 w-4" />
                    {copy.footerCta.primary}
                  </Link>
                </Button>
                <Button asChild variant="secondary">
                  <a href={MCP_DOCS_URL} target="_blank" rel="noopener noreferrer">
                    {copy.footerCta.secondary}
                    <ArrowRight className="ml-1.5 h-4 w-4" />
                  </a>
                </Button>
              </div>
            </div>
          </SiteContainer>
        </section>
      </main>
      <Footer />
      <QuickJump />
    </div>
  );
}
