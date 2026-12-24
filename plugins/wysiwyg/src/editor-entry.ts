import { setMermaidLoader } from './mermaid';
import type { MermaidInstance } from './mermaid';

declare global {
  interface Window {
    SonarMermaid?: {
      render: typeof import('./mermaid').renderMermaid;
      runtime?: MermaidInstance;
    };
  }
}

setMermaidLoader(async () => {
  if (!window.SonarMermaid) {
    await new Promise<void>((resolve, reject) => {
      const script = document.createElement('script');
      script.type = 'module';
      script.src = '/shared/vendor/wysiwyg/mermaid/sonar-mermaid.js';
      script.onload = () => resolve();
      script.onerror = () => reject(new Error('failed to load mermaid bundle'));
      document.head.appendChild(script);
    });
  }
  const mermaid = window.SonarMermaid?.runtime;
  if (!mermaid) throw new Error('mermaid runtime is unavailable');
  return mermaid as MermaidInstance;
});

export { createWysiwyg, isWysiwygStable, wysiwygFallbackReason, type WysiwygOptions, type WysiwygInstance } from './editor';
