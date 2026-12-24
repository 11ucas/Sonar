import mermaid from 'mermaid';
import { renderMermaid, setMermaidLoader } from './mermaid';

setMermaidLoader(async () => mermaid);

export { clearMermaidCache, renderMermaid } from './mermaid';
export type { MermaidRenderOptions, MermaidRenderResult, MermaidTheme } from './mermaid';

export interface SonarMermaidRuntime {
  render: typeof renderMermaid;
  runtime: import('./mermaid').MermaidInstance;
}

window.SonarMermaid = { render: renderMermaid, runtime: mermaid as import('./mermaid').MermaidInstance } as SonarMermaidRuntime;
