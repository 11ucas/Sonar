import type { MermaidConfig } from 'mermaid';

export interface MermaidTheme {
  background: string;
  surface: string;
  elevated: string;
  border: string;
  text: string;
  muted: string;
  accent: string;
}

export interface MermaidRenderOptions {
  theme?: string;
  colors?: Partial<MermaidTheme>;
}

export interface MermaidRenderResult {
  svg: string;
  error: string;
}

export interface MermaidInstance {
  initialize(config: MermaidConfig): void;
  render(id: string, source: string): Promise<{ svg: string }>;
}

type MermaidLoader = () => Promise<MermaidInstance>;

const cache = new Map<string, Promise<MermaidRenderResult>>();
const pending = new Map<string, Promise<MermaidRenderResult>>();
let sequence = 0;
let loader: MermaidLoader | null = null;
let runtime: Promise<MermaidInstance> | null = null;
const svgRootID = /id="(sonar-mermaid-[^"]+)"/;

const DARK_THEME: MermaidTheme = {
  background: 'transparent',
  surface: '#1c1d20',
  elevated: '#25272b',
  border: '#3b3e44',
  text: '#e6e8eb',
  muted: '#9ba0a8',
  accent: '#6f9bff',
};

const LIGHT_THEME: MermaidTheme = {
  background: 'transparent',
  surface: '#f7f8fa',
  elevated: '#ffffff',
  border: '#d8dce2',
  text: '#1f2328',
  muted: '#68717d',
  accent: '#315fda',
};

function cssColor(styles: CSSStyleDeclaration | null | undefined, name: string): string {
  return String(styles?.getPropertyValue(name) || '').trim();
}

function fallbackTheme(theme?: string): MermaidTheme {
  const palette = theme === 'light' ? LIGHT_THEME : DARK_THEME;
  if (typeof document === 'undefined') return palette;
  const root = document.documentElement;
  const styles = root ? getComputedStyle(root) : null;
  return {
    background: cssColor(styles, '--bg-canvas') || palette.background,
    surface: cssColor(styles, '--bg-sidebar') || palette.surface,
    elevated: cssColor(styles, '--bg-elevated') || palette.elevated,
    border: cssColor(styles, '--border-default') || palette.border,
    text: cssColor(styles, '--text-primary') || palette.text,
    muted: cssColor(styles, '--text-muted') || palette.muted,
    accent: cssColor(styles, '--accent-info') || palette.accent,
  };
}

function themeKey(theme: string | undefined, colors: Partial<MermaidTheme> | undefined): string {
  const merged = { ...fallbackTheme(theme), ...colors };
  return `${theme === 'light' ? 'light' : 'dark'}:${Object.values(merged).join('|')}`;
}

function configFor(theme: string | undefined, colors: MermaidTheme): MermaidConfig {
  const light = theme === 'light';
  return {
    startOnLoad: false,
    securityLevel: 'strict',
    // 解析失败时由 Mermaid 自行清理临时节点，避免 body 里残留 "Syntax error in text" 示意图。
    suppressErrorRendering: true,
    theme: 'base',
    darkMode: !light,
    fontFamily: "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif",
    themeVariables: {
      background: colors.background,
      primaryColor: colors.surface,
      primaryTextColor: colors.text,
      primaryBorderColor: colors.border,
      secondaryColor: colors.elevated,
      secondaryTextColor: colors.text,
      secondaryBorderColor: colors.border,
      tertiaryColor: colors.elevated,
      tertiaryTextColor: colors.text,
      tertiaryBorderColor: colors.border,
      lineColor: colors.muted,
      textColor: colors.text,
      mainBkg: colors.surface,
      nodeBorder: colors.border,
      clusterBkg: colors.elevated,
      clusterBorder: colors.border,
      edgeLabelBackground: colors.elevated,
      labelBackground: colors.elevated,
      actorBkg: colors.surface,
      actorBorder: colors.border,
      actorTextColor: colors.text,
      actorLineColor: colors.muted,
      signalColor: colors.text,
      signalTextColor: colors.text,
      noteBkgColor: colors.elevated,
      noteBorderColor: colors.border,
      noteTextColor: colors.text,
      activationBkgColor: colors.surface,
      activationBorderColor: colors.accent,
      sequenceNumberColor: colors.background,
      fontFamily: "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif",
    },
    flowchart: { htmlLabels: false, curve: 'basis' },
    sequence: { useMaxWidth: true },
    gantt: { useMaxWidth: true },
    journey: { useMaxWidth: true },
    gitGraph: { useMaxWidth: true },
    mindmap: { useMaxWidth: true },
  } as MermaidConfig;
}

export function setMermaidLoader(next: MermaidLoader): void {
  loader = next;
  runtime = null;
  cache.clear();
  pending.clear();
}

async function loadRuntime(): Promise<MermaidInstance> {
  if (!loader) throw new Error('Mermaid runtime is not available');
  if (!runtime) {
    runtime = loader().catch((error) => {
      runtime = null;
      throw error;
    });
  }
  return runtime;
}

function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message;
  return String(error || 'Mermaid render failed');
}

function withoutExtraTrailingEnd(source: string): string {
  const lines = source.split('\n');
  let last = lines.length - 1;
  while (last >= 0 && !lines[last].trim()) last--;
  if (last < 0 || lines[last].trim().toLowerCase() !== 'end') return '';
  const subgraphs = lines.filter(line => /^\s*subgraph\b/i.test(line)).length;
  const ends = lines.filter(line => /^\s*end\s*$/i.test(line)).length;
  if (ends <= subgraphs) return '';
  lines.splice(last, 1);
  return lines.join('\n');
}

async function renderUncached(source: string, theme: string | undefined, colors: MermaidTheme): Promise<MermaidRenderResult> {
  let id = '';
  try {
    const mermaid = await loadRuntime();
    mermaid.initialize(configFor(theme, colors));
    id = `sonar-mermaid-${Date.now().toString(36)}-${++sequence}`;
    try {
      const { svg } = await mermaid.render(id, source);
      return { svg, error: '' };
    } catch (error) {
      const repaired = withoutExtraTrailingEnd(source);
      if (!repaired) return { svg: '', error: errorMessage(error) };
      const { svg } = await mermaid.render(`${id}-retry`, repaired);
      return { svg, error: '' };
    }
  } catch (error) {
    return { svg: '', error: errorMessage(error) };
  } finally {
    for (const key of [id, `d${id}`, `${id}-retry`, `d${id}-retry`]) {
      if (typeof document !== 'undefined') document.getElementById(key)?.remove();
    }
  }
}

/**
 * 缓存命中会复用同一份 SVG 字符串。同一张图重复出现时 SVG 内部 id 会冲突，
 * 因此交付前给每次使用换一组独立 id。
 */
function uniqueSvgIDs(svg: string): string {
  const base = svg.match(svgRootID)?.[1];
  if (!base) return svg;
  const next = `sonar-mermaid-${Date.now().toString(36)}-${++sequence}`;
  const escaped = base.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  // 内部 id 都是根 id 加 `-`/`_` 后缀，只排除更长序号（如 -1 与 -10 并存）即可。
  return svg.replace(new RegExp(`${escaped}(?!\\d)`, 'g'), next);
}

/** 懒加载并渲染 Mermaid；相同源码和主题共享一次渲染，失败结果不缓存以便修正后重试 */
export function renderMermaid(source: string, opts: MermaidRenderOptions = {}): Promise<MermaidRenderResult> {
  const code = String(source || '').trim();
  if (!code) return Promise.resolve({ svg: '', error: 'Mermaid source is empty' });
  if (!loader) {
    return Promise.resolve({ svg: '', error: 'Mermaid runtime is not available' });
  }
  const colors = { ...fallbackTheme(opts.theme), ...opts.colors };
  const key = `${themeKey(opts.theme, opts.colors)}\n${code}`;
  const hit = cache.get(key);
  if (hit) return hit.then(result => ({ ...result, svg: uniqueSvgIDs(result.svg) }));
  const running = pending.get(key);
  if (running) return running.then(result => ({ ...result, svg: uniqueSvgIDs(result.svg) }));
  const task = renderUncached(code, opts.theme, colors).then((result) => {
    pending.delete(key);
    if (!result.error) cache.set(key, Promise.resolve(result));
    return result;
  }, (error) => {
    pending.delete(key);
    return { svg: '', error: errorMessage(error) };
  });
  pending.set(key, task);
  return task;
}

export function clearMermaidCache(): void {
  cache.clear();
  pending.clear();
}
