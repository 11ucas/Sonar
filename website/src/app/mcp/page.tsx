"use client";

import type { ReactNode } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, Download } from "lucide-react";
import Footer from "@/components/navigation/footer";
import { Navbar } from "@/components/navigation/navbar";
import { Button } from "@/components/ui/button";
import {
  CrossTick,
  MonoTag,
  SectionHeader,
  SiteContainer,
} from "@/components/site/architectural";
import { CommandBar, CopyButton } from "@/components/site/copy-command";
import { EngineeringFrame, FrameWindowBar } from "@/components/site/engineering-frame";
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
    <div className="flex items-start gap-2 border border-border/70 bg-background px-2.5 py-2">
      <span className="select-none font-mono text-[10px] text-muted-foreground/55">$</span>
      <code className="min-w-0 flex-1 whitespace-pre-wrap break-all font-mono text-[10px] leading-5 text-foreground">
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
    <div className="overflow-hidden rounded-sm border border-white/12 bg-[#070707]">
      <div className="flex items-center justify-between border-b border-white/10 px-3 py-2">
        <span className="font-mono text-[9px] uppercase tracking-[0.14em] text-zinc-500">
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
      <pre className="max-h-[360px] overflow-auto p-3 font-mono text-[10px] leading-5 text-zinc-300">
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
    <section id={id} className="scroll-mt-20 border-t border-border/70">
      <SiteContainer>
        <SectionHeader eyebrow={eyebrow} title={title} description={description} />
        <div className="py-8">{children}</div>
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

  return (
    <div className="flex min-h-screen flex-col bg-background">
      <Navbar />
      <main id="top" className="flex-1">
        <section className="relative isolate overflow-hidden border-b border-border/70">
          <div
            aria-hidden="true"
            className="blueprint-grid pointer-events-none absolute inset-0 -z-10 opacity-30"
          />
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-y-0 left-1/2 hidden w-full max-w-[1240px] -translate-x-1/2 border-x border-border/40 xl:block"
          >
            <CrossTick className="absolute -left-[6px] -top-[6px]" />
            <CrossTick className="absolute -right-[6px] -top-[6px]" />
            <CrossTick className="absolute -bottom-[6px] -left-[6px]" />
            <CrossTick className="absolute -bottom-[6px] -right-[6px]" />
          </div>
          <SiteContainer className="py-10 sm:py-14">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <Link
                href={home}
                className="inline-flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-[0.12em] text-muted-foreground transition-colors hover:text-foreground"
              >
                <ArrowLeft className="h-3.5 w-3.5" />
                {copy.backHome}
              </Link>
              <div className="flex items-center gap-2">
                <MonoTag>LOCAL IPC</MonoTag>
                <MonoTag tone="muted">AUDIT ON</MonoTag>
              </div>
            </div>

            <div className="mt-9 grid gap-8 lg:grid-cols-[minmax(0,1.12fr)_minmax(0,0.88fr)] lg:items-end">
              <div>
                <div className="flex items-center gap-3">
                  <CrossTick />
                  <span className="mono-label text-muted-foreground">{copy.eyebrow}</span>
                </div>
                <h1 className="mt-5 max-w-4xl text-balance text-[2.4rem] font-semibold leading-[1.02] tracking-[-0.055em] text-foreground sm:text-5xl lg:text-[3.7rem]">
                  {copy.title}
                </h1>
              </div>
              <div>
                <p className="text-balance text-[15px] leading-7 text-muted-foreground sm:text-base">
                  {copy.subtitle}
                </p>
                <div className="mt-5 flex flex-wrap items-center gap-2.5">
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

            <div className="mt-9 max-w-2xl">
              <CommandBar
                label={copy.quickLabel}
                command={copy.quickCommand}
                note={copy.quickNote}
                {...copyLabels}
              />
            </div>

            <div className="mt-9 grid grid-cols-2 border-l border-t border-border/70 lg:grid-cols-4">
              {copy.specStrip.map((spec, index) => (
                <div
                  key={spec.label}
                  className="border-b border-r border-border/70 bg-card/25 p-4 sm:p-5"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono text-[9px] uppercase tracking-[0.14em] text-muted-foreground">
                      {spec.label}
                    </span>
                    <span className="font-mono text-[9px] text-muted-foreground/50">
                      0{index + 1}
                    </span>
                  </div>
                  <div className="mt-2 font-mono text-xs leading-5 text-foreground sm:text-[13px]">
                    {spec.value}
                  </div>
                </div>
              ))}
            </div>
          </SiteContainer>
        </section>

        <ManualSection
          id="setup"
          eyebrow={copy.steps.eyebrow}
          title={copy.steps.title}
          description={plain(copy.steps.description)}
        >
          <div className="grid border-l border-t border-border/70 md:grid-cols-3">
            {copy.steps.items.map((step) => (
              <div key={step.code} className="border-b border-r border-border/70 bg-card/25 p-5">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-[10px] text-muted-foreground/65">{step.code}</span>
                  <CrossTick className="text-muted-foreground/60" />
                </div>
                <h3 className="mt-4 text-lg font-semibold tracking-[-0.02em] text-foreground">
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
          <div className="grid border-l border-t border-border/70 md:grid-cols-3">
            {copy.whenClosed.modes.map((mode, index) => (
              <div key={mode.value} className="flex flex-col border-b border-r border-border/70 bg-card/25 p-5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <code className="border border-border bg-background px-2 py-1 font-mono text-[10px] text-foreground">
                    --when-closed={mode.value}
                  </code>
                  {index === 0 ? <MonoTag tone="inverse">DEFAULT</MonoTag> : null}
                </div>
                <h3 className="mt-4 text-base font-semibold text-foreground">{mode.title}</h3>
                <p className="mt-2 text-xs leading-6 text-muted-foreground">{mode.description}</p>
                <div className="mt-auto border-t border-border/70 pt-3 text-[11px] leading-5 text-muted-foreground">
                  <span className="mr-1.5 font-mono text-[9px] uppercase tracking-[0.12em] text-foreground/70">
                    {copy.whenClosed.bestForLabel}
                  </span>
                  {mode.bestFor}
                </div>
              </div>
            ))}
          </div>
          <p className="mt-5 border-l-2 border-foreground bg-muted/30 px-4 py-3 text-xs leading-6 text-muted-foreground">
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
                  "flex min-w-0 flex-col border border-border/70 bg-card/25 p-5",
                  config.id === "generic" && "lg:col-span-2",
                )}
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="flex items-baseline gap-3">
                    <span className="font-mono text-[10px] text-muted-foreground/60">
                      0{index + 1}
                    </span>
                    <h3 className="text-lg font-semibold tracking-[-0.02em] text-foreground">
                      {config.name}
                    </h3>
                  </div>
                  <MonoTag tone="muted">{config.mode}</MonoTag>
                </div>

                <div className="mt-4">
                  <div className="mono-label text-muted-foreground">{copy.clients.targetLabel}</div>
                  <div className="mt-2 whitespace-pre-line break-all border border-border/70 bg-background px-3 py-2 font-mono text-[10px] leading-5 text-foreground/85">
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
          id="tools"
          eyebrow={copy.tools.eyebrow}
          title={copy.tools.title}
          description={plain(copy.tools.description)}
        >
          <div className="overflow-hidden border border-border/70">
            <div className="hidden grid-cols-[minmax(0,0.42fr)_minmax(0,0.3fr)_minmax(0,1.2fr)] border-b border-border/70 bg-muted/20 px-4 py-3 font-mono text-[9px] uppercase tracking-[0.14em] text-muted-foreground md:grid">
              <span>{copy.tools.nameLabel}</span>
              <span>{copy.tools.purposeLabel}</span>
              <span />
            </div>
            <div className="divide-y divide-border/70">
              {copy.tools.items.map((tool) => (
                <div
                  key={tool.name}
                  className="grid gap-2 px-4 py-4 md:grid-cols-[minmax(0,0.42fr)_minmax(0,0.3fr)_minmax(0,1.2fr)] md:gap-4"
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
          id="resources"
          eyebrow={copy.resources.eyebrow}
          title={copy.resources.title}
          description={plain(copy.resources.description)}
        >
          <div className="overflow-hidden border border-border/70">
            <div className="hidden grid-cols-[minmax(0,0.46fr)_minmax(0,0.28fr)_minmax(0,1.18fr)] border-b border-border/70 bg-muted/20 px-4 py-3 font-mono text-[9px] uppercase tracking-[0.14em] text-muted-foreground md:grid">
              <span>{copy.resources.uriLabel}</span>
              <span>{copy.resources.purposeLabel}</span>
              <span />
            </div>
            <div className="divide-y divide-border/70">
              {copy.resources.items.map((resource) => (
                <div
                  key={resource.uri}
                  className="grid gap-2 px-4 py-4 md:grid-cols-[minmax(0,0.46fr)_minmax(0,0.28fr)_minmax(0,1.18fr)] md:gap-4"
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
          id="security"
          eyebrow={copy.security.eyebrow}
          title={copy.security.title}
          description={plain(copy.security.description)}
        >
          <div className="grid gap-5 lg:grid-cols-2">
            <div className="border border-border/70 bg-card/25">
              <div className="flex items-center justify-between gap-3 border-b border-border/70 px-4 py-3">
                <span className="mono-label text-foreground/85">{copy.security.modelLabel}</span>
                <MonoTag tone="inverse">FAIL CLOSED</MonoTag>
              </div>
              <div>
                {copy.security.modelSteps.map((step) => (
                  <div
                    key={step}
                    className="whitespace-pre-wrap border-b border-border/70 px-4 py-3 font-mono text-[10px] leading-5 text-foreground/85 last:border-b-0"
                  >
                    {step}
                  </div>
                ))}
              </div>
            </div>

            <div className="border border-border/70 bg-card/25">
              <div className="flex items-center justify-between gap-3 border-b border-border/70 px-4 py-3">
                <span className="mono-label text-foreground/85">
                  {copy.security.categoriesLabel}
                </span>
                <MonoTag tone="muted">8 RULES</MonoTag>
              </div>
              <div>
                {copy.security.categories.map((category, index) => (
                  <div
                    key={category}
                    className="flex items-start gap-3 border-b border-border/70 px-4 py-3 text-xs leading-5 text-foreground/85 last:border-b-0"
                  >
                    <span className="mt-0.5 font-mono text-[9px] text-muted-foreground/60">
                      {String(index + 1).padStart(2, "0")}
                    </span>
                    <span>{category}</span>
                  </div>
                ))}
              </div>
            </div>
          </div>

          <div className="mt-5 grid border-l border-t border-border/70 sm:grid-cols-2">
            {copy.security.points.map((point) => (
              <div key={point.title} className="border-b border-r border-border/70 bg-card/20 p-5">
                <div className="flex items-center justify-between gap-3">
                  <CrossTick className="text-foreground/70" />
                  <span className="font-mono text-[10px] text-muted-foreground/50">GUARD</span>
                </div>
                <h3 className="mt-4 text-[15px] font-semibold text-foreground">{point.title}</h3>
                <p className="mt-2 text-xs leading-6 text-muted-foreground">{point.description}</p>
              </div>
            ))}
          </div>

          <div className="mt-5">
            <EngineeringFrame
              slot="MCP / AUDIT SAMPLE"
              title={copy.security.auditLabel}
              status="LOCAL ONLY"
              mediaNote="operation_logs"
            >
              <FrameWindowBar title={copy.security.auditLabel} meta="source=mcp" />
              <div className="p-4 font-mono text-[10px] leading-5">
                {copy.security.auditLines.map((line, index) => (
                  <div
                    key={line}
                    className="flex gap-3 border-b border-white/[0.06] py-2 last:border-b-0"
                  >
                    <span className="w-4 shrink-0 text-right text-zinc-700">
                      {String(index + 1).padStart(2, "0")}
                    </span>
                    <code
                      className={cn(
                        "min-w-0 whitespace-pre-wrap break-all",
                        line.includes("result=deny") ? "text-zinc-100" : "text-zinc-400",
                      )}
                    >
                      {line}
                    </code>
                  </div>
                ))}
              </div>
              <div className="border-t border-white/10 px-4 py-2.5 text-[9px] leading-4 text-zinc-500">
                {copy.security.auditNote}
              </div>
            </EngineeringFrame>
          </div>
        </ManualSection>

        <section className="border-t border-border/70">
          <SiteContainer className="py-12 md:py-16">
            <div className="relative overflow-hidden border border-border/70 bg-card/35 p-6 sm:p-10">
              <CrossTick className="absolute -left-[6px] -top-[6px]" />
              <CrossTick className="absolute -right-[6px] -top-[6px]" />
              <CrossTick className="absolute -bottom-[6px] -left-[6px]" />
              <CrossTick className="absolute -bottom-[6px] -right-[6px]" />
              <div className="grid gap-6 md:grid-cols-[minmax(0,1fr)_auto] md:items-center">
                <div>
                  <h2 className="max-w-2xl text-balance text-2xl font-semibold tracking-[-0.035em] text-foreground sm:text-3xl">
                    {copy.footerCta.title}
                  </h2>
                  <p className="mt-3 max-w-2xl text-sm leading-7 text-muted-foreground">
                    {copy.footerCta.description}
                  </p>
                </div>
                <div className="flex flex-col gap-2 sm:flex-row md:flex-col">
                  <Button asChild>
                    <a href={MCP_DOCS_URL} target="_blank" rel="noopener noreferrer">
                      {copy.footerCta.primary}
                      <ArrowRight className="ml-2 h-4 w-4" />
                    </a>
                  </Button>
                  <Button asChild variant="secondary">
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
