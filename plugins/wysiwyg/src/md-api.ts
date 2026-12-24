// 编辑器包通过全局 SonarMarkdown 访问预加载的 Markdown 转换层，避免与预览包重复打包 markdown-it。

export interface MarkdownApi {
  markdownToEditorHtml(markdown: string): string;
  editorJsonToMarkdown(doc: unknown): string;
  renderRawHtmlPreview(raw: string, resolveImgSrc?: (src: string) => string, softLineBreaks?: boolean): string;
  isAllowedImage(src: string): boolean;
  markdownHasInlineHtml(markdown: string): boolean;
  decodeRawHtmlB64(value: string): string;
  encodeRawHtml(raw: string): string;
  markdownToCleanHtml(markdown: string, opts?: Record<string, unknown>): string;
  mermaidSourceFromElement(el: Element): string;
}

export function mdApi(): MarkdownApi {
  const api = (globalThis as { SonarMarkdown?: MarkdownApi }).SonarMarkdown;
  if (!api) throw new Error('SonarMarkdown runtime is not loaded');
  return api;
}
