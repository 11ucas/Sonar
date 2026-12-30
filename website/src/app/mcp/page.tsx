"use client";

import type { ReactNode } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, Download } from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import { MonoTag, SectionHeader, SiteContainer } from "@/components/site/architectural";
import { CommandBar, CopyButton } from "@/components/site/copy-command";
import { EngineeringFrame } from "@/components/site/engineering-frame";
import { QuickJump } from "@/components/site/quick-jump";
import { useSite } from "@/components/site/site-provider";
import { mcpCopyByLang } from "@/lib/mcp";
import { MCP_DOCS_URL } from "@/lib/site";
import { assetPath, cn } from "@/lib/utils";

function plain(text: string) {
  return text.replace(/`/g, "");
}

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
    <div className="flex items-start gap-2 rounded-lg border border-border/70 bg-background px-3 py-2">
      <span className="select-none font-mono text-[11px] text-muted-foreground/60">$</span>
      <code className="min-w-0 flex-1 whitespace-pre-wrap break-all font-mono text-[11px] leading-5 text-foreground">
        {command}
      </code>
      <CopyButton
        text={command}
        label={copyLabel}
        copiedLabel={copiedLabel}
        failedLabel={failedLabel}
        compact
        className="h-6 px-1.5"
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
    <div className="overflow-hidden rounded-lg border border-white/[0.1] bg-[#08080a]">
      <div className="flex items-center justify-between border-b border-white/[0.08] px-3.5 py-2">
        <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-zinc-500">
          {label}
        </span>
        <CopyButton
          text={code}
          label={copyLabel}
          copiedLabel={copiedLabel}
          failedLabel={failedLabel}
          compact
          className="border-white/15 bg-black text-zinc-400 hover:border-white/35 hover:text-white"
        />
      </div>
      <pre className="max-h-[360px] overflow-auto p-3.5 font-mono text-[11px] leading-5 text-zinc-300">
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
    <section id={id} className="scroll-mt-24 border-t border-border/50 py-16 sm:py-20">
      <SiteContainer>
        <SectionHeader align="left" eyebrow={eyebrow} title={title} description={description} />
        <div className="mt-10">{children}</div>
      </SiteContainer>
    </section>
  );
}

export default function MCPPage() {
  const { lang, t } = useSite();
  const copy = mcpCopyByLang[lang];
  const home = assetPath("/");
  const copyLabels = {
    copyLabel: t.common.copy,
    copiedLabel: t.common.copied,
    failedLabel: t.common.copyFailed,
  };

  const anchorNav = [
    { id: "setup", label: copy.steps.eyebrow },
    { id: "lifecycle", label: copy.whenClosed.eyebrow },
    { id: "clients", label: copy.clients.eyebrow },
    { id: "tools", label: copy.tools.eyebrow },
    { id: "resources", label: copy.resources.eyebrow },
    { id: "security", label: copy.security.eyebrow },
  ];

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="relative isolate overflow-hidden">
          <div
            aria-hidden="true"
            className="hero-spotlight pointer-events-none absolute inset-x-0 top-0 -z-10 h-[440px]"
          />
          <SiteContainer className="pb-14 pt-12 sm:pt-16">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <Link
                href={home}
                className="inline-flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground transition-colors hover:text-foreground"
              >
                <ArrowLeft className="h-3.5 w-3.5" />
                {copy.backHome}
              </Link>
              <div className="flex items-center gap-2">
                <MonoTag>LOCAL IPC</MonoTag>
                <MonoTag tone="muted">AUDIT ON</MonoTag>
              </div>
            </div>

            <div className="mt-10 max-w-4xl">
              <div className="mono-label text-muted-foreground">{copy.eyebrow}</div>
              <h1 className="mt-4 text-balance text-4xl font-semibold leading-[1.04] tracking-[-0.045em] text-foreground sm:text-5xl lg:text-[3.5rem]">
                {copy.title}
              </h1>
              <p className="mt-5 max-w-2xl text-balance text-base leading-7 text-muted-foreground sm:text-lg">
                {copy.subtitle}
              </p>

              <div className="mt-7 flex flex-wrap items-center gap-3">
                <Button asChild size="sm" className="rounded-full px-5">
                  <a href={MCP_DOCS_URL} target="_blank" rel="noopener noreferrer">
                    {copy.primaryCta}
                    <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
                  </a>
                </Button>
                <Button asChild variant="secondary" size="sm" className="rounded-full px-5">
                  <Link href={home}>
                    <ArrowLeft className="mr-1.5 h-3.5 w-3.5" />
                    {copy.secondaryCta}
                  </Link>
                </Button>
              </div>
            </div>

            <div className="mt-9 max-w-2xl">
              <CommandBar
                label={copy.quickLabel}
                command={copy.quickCommand}
                note={copy.quickNote}
                {...copyLabels}
              />
            </div>

            <div className="mt-9 grid grid-cols-2 gap-3 lg:grid-cols-4">
              {copy.specStrip.map((spec) => (
                <div
                  key={spec.label}
                  className="rounded-xl border border-border/60 bg-card/40 p-4 sm:p-5"
                >
                  <div className="font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground">
                    {spec.label}
                  </div>
                  <div className="mt-2 font-mono text-sm text-foreground">{spec.value}</div>
                </div>
              ))}
            </div>

            <nav
              aria-label="MCP sections"
              className="mt-8 flex flex-wrap items-center gap-2 border-t border-border/50 pt-6"
            >
              {anchorNav.map((item) => (
                <a
                  key={item.id}
                  href={`#${item.id}`}
                  className="rounded-full border border-border/70 bg-card/40 px-3 py-1.5 font-mono text-[10px] text-muted-foreground transition-colors hover:border-foreground/40 hover:text-foreground"
                >
                  {item.label}
                </a>
              ))}
            </nav>
          </SiteContainer>
        </section>

        <ManualSection
          id="setup"
          eyebrow={copy.steps.eyebrow}
          title={copy.steps.title}
          description={plain(copy.steps.description)}
        >
          <div className="grid gap-4 md:grid-cols-3">
            {copy.steps.items.map((step) => (
              <div key={step.code} className="rounded-xl border border-border/60 bg-card/35 p-6">
                <span className="font-mono text-xs text-muted-foreground">{step.code}</span>
                <h3 className="mt-3 text-lg font-semibold tracking-[-0.02em] text-foreground">
                  {step.title}
                </h3>
                <p className="mt-2 text-xs leading-6 text-muted-foreground">{step.description}</p>
                {step.command ? (
                  <div className="mt-4">
                    <InlineCommand command={step.command} {...copyLabels} />
                  </div>
                ) : null}
              </div>
            ))}
          </div>
        </ManualSection>

        <ManualSection
          id="lifecycle"
          eyebrow={copy.whenClosed.eyebrow}
          title={copy.whenClosed.title}
          description={plain(copy.whenClosed.description)}
        >
          <div className="grid gap-4 md:grid-cols-3">
            {copy.whenClosed.modes.map((mode, index) => (
              <div
                key={mode.value}
                className="flex flex-col rounded-xl border border-border/60 bg-card/35 p-6"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <code className="rounded-md border border-border/80 bg-background px-2.5 py-1 font-mono text-[11px] text-foreground">
                    --when-closed={mode.value}
                  </code>
                  {index === 0 ? <MonoTag tone="inverse">DEFAULT</MonoTag> : null}
                </div>
                <h3 className="mt-4 text-base font-semibold text-foreground">{mode.title}</h3>
                <p className="mt-2 text-xs leading-6 text-muted-foreground">{mode.description}</p>
                <div className="mt-auto border-t border-border/50 pt-3 text-[11px] leading-5 text-muted-foreground">
                  <span className="mr-1.5 font-mono text-[10px] uppercase tracking-[0.1em] text-foreground/80">
                    {copy.whenClosed.bestForLabel}
                  </span>
                  {mode.bestFor}
                </div>
              </div>
            ))}
          </div>
          <p className="mt-5 rounded-xl border border-border/60 bg-muted/25 px-5 py-3.5 text-xs leading-6 text-muted-foreground">
            {copy.whenClosed.note}
          </p>
        </ManualSection>

        <ManualSection
          id="clients"
          eyebrow={copy.clients.eyebrow}
          title={copy.clients.title}
          description={plain(copy.clients.description)}
        >
          <div className="grid gap-4 lg:grid-cols-2">
            {copy.clients.configs.map((config, index) => (
              <article
                key={config.id}
                className={cn(
                  "flex min-w-0 flex-col rounded-xl border border-border/60 bg-card/35 p-6",
                  config.id === "generic" && "lg:col-span-2",
                )}
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="flex items-baseline gap-3">
                    <span className="font-mono text-xs text-muted-foreground">0{index + 1}</span>
                    <h3 className="text-lg font-semibold tracking-[-0.02em] text-foreground">
                      {config.name}
                    </h3>
                  </div>
                  <MonoTag tone="muted">{config.mode}</MonoTag>
                </div>

                <div className="mt-4">
                  <div className="mono-label text-muted-foreground">{copy.clients.targetLabel}</div>
                  <div className="mt-2 whitespace-pre-line break-all rounded-lg border border-border/70 bg-background px-3 py-2 font-mono text-[11px] leading-5 text-foreground/85">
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

                <p className="mt-3 text-xs leading-5 text-muted-foreground">{config.note}</p>
              </article>
            ))}
          </div>
        </ManualSection>

        <ManualSection
          id="tools"
          eyebrow={copy.tools.eyebrow}
          title={copy.tools.title}
          description={plain(copy.tools.description)}
        >
          <div className="overflow-hidden rounded-xl border border-border/60 bg-card/35">
            <div className="hidden grid-cols-[minmax(0,0.42fr)_minmax(0,0.3fr)_minmax(0,1.2fr)] border-b border-border/60 bg-muted/20 px-5 py-3 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground md:grid">
              <span>{copy.tools.nameLabel}</span>
              <span>{copy.tools.purposeLabel}</span>
              <span />
            </div>
            <div className="divide-y divide-border/50">
              {copy.tools.items.map((tool) => (
                <div
                  key={tool.name}
                  className="grid gap-2 px-5 py-4 md:grid-cols-[minmax(0,0.42fr)_minmax(0,0.3fr)_minmax(0,1.2fr)] md:gap-4"
                >
                  <code className="break-all font-mono text-xs text-foreground">{tool.name}</code>
                  <div className="text-xs font-medium text-foreground">{tool.title}</div>
                  <p className="text-xs leading-6 text-muted-foreground">{tool.description}</p>
                </div>
              ))}
            </div>
          </div>
        </ManualSection>

        <ManualSection
          id="resources"
          eyebrow={copy.resources.eyebrow}
          title={copy.resources.title}
          description={plain(copy.resources.description)}
        >
          <div className="overflow-hidden rounded-xl border border-border/60 bg-card/35">
            <div className="hidden grid-cols-[minmax(0,0.46fr)_minmax(0,0.28fr)_minmax(0,1.18fr)] border-b border-border/60 bg-muted/20 px-5 py-3 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground md:grid">
              <span>{copy.resources.uriLabel}</span>
              <span>{copy.resources.purposeLabel}</span>
              <span />
            </div>
            <div className="divide-y divide-border/50">
              {copy.resources.items.map((resource) => (
                <div
                  key={resource.uri}
                  className="grid gap-2 px-5 py-4 md:grid-cols-[minmax(0,0.46fr)_minmax(0,0.28fr)_minmax(0,1.18fr)] md:gap-4"
                >
                  <code className="break-all font-mono text-xs text-foreground">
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
          id="security"
          eyebrow={copy.security.eyebrow}
          title={copy.security.title}
          description={plain(copy.security.description)}
        >
          <div className="grid gap-5 lg:grid-cols-2">
            <div className="overflow-hidden rounded-xl border border-border/60 bg-card/35">
              <div className="flex items-center justify-between gap-3 border-b border-border/60 px-5 py-3.5">
                <span className="mono-label text-foreground/85">{copy.security.modelLabel}</span>
                <MonoTag tone="inverse">FAIL CLOSED</MonoTag>
              </div>
              <div className="divide-y divide-border/50">
                {copy.security.modelSteps.map((step) => (
                  <div
                    key={step}
                    className="whitespace-pre-wrap px-5 py-3 font-mono text-[11px] leading-5 text-foreground/85"
                  >
                    {step}
                  </div>
                ))}
              </div>
            </div>

            <div className="overflow-hidden rounded-xl border border-border/60 bg-card/35">
              <div className="flex items-center justify-between gap-3 border-b border-border/60 px-5 py-3.5">
                <span className="mono-label text-foreground/85">
                  {copy.security.categoriesLabel}
                </span>
                <MonoTag tone="muted">8 RULES</MonoTag>
              </div>
              <div className="divide-y divide-border/50">
                {copy.security.categories.map((category, index) => (
                  <div
                    key={category}
                    className="flex items-start gap-3 px-5 py-3 text-xs leading-5 text-foreground/85"
                  >
                    <span className="mt-0.5 font-mono text-[10px] text-muted-foreground">
                      {String(index + 1).padStart(2, "0")}
                    </span>
                    <span>{category}</span>
                  </div>
                ))}
              </div>
            </div>
          </div>

          <div className="mt-5 grid gap-4 sm:grid-cols-2">
            {copy.security.points.map((point) => (
              <div key={point.title} className="rounded-xl border border-border/60 bg-card/35 p-5">
                <h3 className="text-[15px] font-semibold text-foreground">{point.title}</h3>
                <p className="mt-2 text-xs leading-6 text-muted-foreground">{point.description}</p>
              </div>
            ))}
          </div>

          <div className="mt-6">
            <EngineeringFrame
              slot="mcp-audit-sample"
              title={copy.security.auditLabel}
              meta="operation_logs · LOCAL ONLY"
            >
              <div className="divide-y divide-white/[0.07] p-4 font-mono text-[11px] leading-5">
                {copy.security.auditLines.map((line, index) => (
                  <div key={line} className="flex gap-3 py-2.5">
                    <span className="w-5 shrink-0 text-right text-zinc-600">
                      {String(index + 1).padStart(2, "0")}
                    </span>
                    <code
                      className={cn(
                        "min-w-0 whitespace-pre-wrap break-all",
                        line.includes("result=deny") ? "text-red-200" : "text-zinc-300",
                      )}
                    >
                      {line}
                    </code>
                  </div>
                ))}
              </div>
              <div className="border-t border-white/[0.08] px-5 py-3 text-[11px] leading-5 text-zinc-500">
                {copy.security.auditNote}
              </div>
            </EngineeringFrame>
          </div>
        </ManualSection>

        <section className="border-t border-border/50">
          <SiteContainer className="py-16">
            <div className="rounded-2xl border border-border/70 bg-card/50 p-8 sm:p-10">
              <div className="grid gap-6 md:grid-cols-[minmax(0,1fr)_auto] md:items-center">
                <div>
                  <h2 className="max-w-2xl text-balance text-2xl font-semibold tracking-[-0.035em] text-foreground sm:text-3xl">
                    {copy.footerCta.title}
                  </h2>
                  <p className="mt-3 max-w-2xl text-sm leading-7 text-muted-foreground">
                    {copy.footerCta.description}
                  </p>
                </div>
                <div className="flex flex-col gap-2.5 sm:flex-row md:flex-col">
                  <Button asChild className="rounded-full px-5">
                    <a href={MCP_DOCS_URL} target="_blank" rel="noopener noreferrer">
                      {copy.footerCta.primary}
                      <ArrowRight className="ml-2 h-4 w-4" />
                    </a>
                  </Button>
                  <Button asChild variant="secondary" className="rounded-full px-5">
                    <Link href={`${home}#install`}>
                      <Download className="mr-2 h-4 w-4" />
                      {copy.footerCta.secondary}
                    </Link>
                  </Button>
                </div>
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
