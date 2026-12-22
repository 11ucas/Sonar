import { isHistoryTransaction } from '@tiptap/pm/history';
import type { Node as PMNode } from '@tiptap/pm/model';
import { Plugin, PluginKey } from '@tiptap/pm/state';
import { AddMarkStep, RemoveMarkStep, ReplaceStep } from '@tiptap/pm/transform';
import { Decoration, DecorationSet } from '@tiptap/pm/view';

export interface HljsLike {
  getLanguage?: (language: string) => unknown;
  highlight: (code: string, options: { language: string; ignoreIllegals?: boolean }) => { value: string };
  highlightAuto?: (code: string) => { value: string };
}

export type HighlighterSource = () => HljsLike | undefined;
export const codeHighlightKey = new PluginKey<DecorationSet>('codeHighlight');

// 把 highlight.js 输出的带 class HTML 转成 ProseMirror 行内装饰，复用 Sonar 主题的 .hljs-* 配色。
function decorationsFromHtml(html: string, pos: number): { result: Decoration[]; length: number } {
  const tpl = document.createElement('template');
  tpl.innerHTML = html;
  const result: Decoration[] = [];
  let offset = pos + 1;
  const start = offset;
  const visit = (parent: ParentNode, classes: string[]) => {
    for (const child of Array.from(parent.childNodes)) {
      if (child.nodeType === 3) {
        const len = (child.nodeValue || '').length;
        if (!len) continue;
        const end = offset + len;
        if (classes.length) result.push(Decoration.inline(offset, end, { class: classes.join(' ') }));
        offset = end;
      } else if (child.nodeType === 1) {
        const el = child as HTMLElement;
        const own = el.className ? el.className.split(/\s+/).filter(Boolean) : [];
        visit(el, own.length ? classes.concat(own) : classes);
      }
    }
  };
  visit(tpl.content, []);
  return { result, length: offset - start };
}

export function blockDecorations(node: PMNode, pos: number, source: HighlighterSource): Decoration[] {
  const hljs = source();
  if (!hljs) return [];
  try {
    const language = String(node.attrs.language || '').trim();
    const code = node.textContent;
    if (!code) return [];
    let html: string;
    if (language && hljs.getLanguage?.(language)) {
      html = hljs.highlight(code, { language, ignoreIllegals: true }).value;
    } else if (hljs.highlightAuto) {
      html = hljs.highlightAuto(code).value;
    } else {
      return [];
    }
    const { result, length } = decorationsFromHtml(html, pos);
    return length === node.content.size ? result : [];
  } catch {
    // 单块解析失败时保留纯文本，继续处理后面的代码块。
    return [];
  }
}

export function fullHighlight(doc: PMNode, source: HighlighterSource): DecorationSet {
  const all: Decoration[] = [];
  doc.descendants((node, pos) => {
    if (node.type.name !== 'codeBlock') return;
    for (const item of blockDecorations(node, pos, source)) all.push(item);
    return false;
  });
  return DecorationSet.create(doc, all);
}

export function isBulkEdit(tr: { getMeta: (key: string) => unknown }): boolean {
  const event = tr.getMeta('uiEvent');
  return !!(tr.getMeta('paste') || event === 'paste' || event === 'drop' || tr.getMeta('blueBulkEdit'));
}

export function codeHighlight(source: HighlighterSource): Plugin<DecorationSet> {
  return new Plugin<DecorationSet>({
    key: codeHighlightKey,
    state: {
      init: (_, state) => fullHighlight(state.doc, source),
      apply(tr, previous, state) {
        if (!tr.docChanged) return previous;
        const root = tr.getMeta('appendedTransaction');
        if (tr.steps.length !== 1 || isBulkEdit(tr) || isHistoryTransaction(tr)
          || (root && (isHistoryTransaction(root) || isBulkEdit(root)))) return fullHighlight(tr.doc, source);
        if (tr.steps[0] instanceof AddMarkStep || tr.steps[0] instanceof RemoveMarkStep) {
          return previous.map(tr.mapping, tr.doc);
        }
        const step = tr.steps[0];
        if (!(step instanceof ReplaceStep) || step.slice.openStart || step.slice.openEnd) return fullHighlight(tr.doc, source);
        for (let i = 0; i < step.slice.content.childCount; i++) {
          if (!step.slice.content.child(i).isText) return fullHighlight(tr.doc, source);
        }
        const next = tr.doc.resolve(tr.mapping.map(step.from, -1));
        const previousDoc = state.doc.resolve(step.from);
        if (next.parent.type.name !== 'codeBlock') return fullHighlight(tr.doc, source);
        const mapped = previous.map(tr.mapping, tr.doc);
        const from = next.start();
        const to = next.end();
        const old = mapped.find(from, to).filter(item => item.from >= from && item.to <= to);
        return mapped.remove(old).add(tr.doc, blockDecorations(next.parent, next.before(), source));
      },
    },
    props: { decorations: state => codeHighlightKey.getState(state) },
  });
}
