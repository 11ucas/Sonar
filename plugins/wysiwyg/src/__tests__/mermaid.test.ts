import { beforeEach, describe, expect, it } from 'vitest';
import { clearMermaidCache, renderMermaid, setMermaidLoader, type MermaidInstance } from '../mermaid';

describe('Mermaid 渲染', () => {
  beforeEach(() => {
    clearMermaidCache();
  });

  it('仅对多余的末尾顶层 end 重试渲染，源码本身不变', async () => {
    const calls: string[] = [];
    const configs: unknown[] = [];
    const runtime: MermaidInstance = {
      initialize(config) {
        configs.push(config);
      },
      async render(_id, source) {
        calls.push(source);
        if (calls.length === 1) throw new Error('Parse error');
        return { svg: '<svg data-render="1"></svg>' };
      },
    };
    setMermaidLoader(async () => runtime);
    const source = 'flowchart LR\n  subgraph A\n    A --> B\n  end\nend';
    const result = await renderMermaid(source, { theme: 'dark' });
    expect(result).toEqual({ svg: '<svg data-render="1"></svg>', error: '' });
    expect(calls).toHaveLength(2);
    expect(calls[0]).toBe(source);
    expect(calls[1]).toBe('flowchart LR\n  subgraph A\n    A --> B\n  end');
    // 解析失败时让 Mermaid 自行清理错误示意图，避免页面底部残留 "Syntax error in text"。
    expect(configs[0]).toMatchObject({ suppressErrorRendering: true });
  });

  it('其他语法错误回退为错误信息并清掉 Mermaid 残留节点', async () => {
    const runtime: MermaidInstance = {
      initialize() {},
      async render(id) {
        const leaked = document.createElement('div');
        leaked.id = `d${id}`;
        const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
        svg.id = id;
        svg.textContent = 'Syntax error in text';
        leaked.append(svg);
        document.body.append(leaked);
        throw new Error('Parse error');
      },
    };
    setMermaidLoader(async () => runtime);
    const result = await renderMermaid('flowchart LR\n  A[开始 -- B[结束', { theme: 'dark' });
    expect(result.svg).toBe('');
    expect(result.error).toBe('Parse error');
    expect(document.body.textContent).not.toContain('Syntax error in text');
  });

  it('重试成功后源码围栏不被改动', async () => {
    const calls: string[] = [];
    const runtime: MermaidInstance = {
      initialize() {},
      async render(id, source) {
        calls.push(id);
        if (calls.length === 1) {
          const leaked = document.createElement('div');
          leaked.id = `d${id}`;
          document.body.append(leaked);
          throw new Error('Parse error');
        }
        return { svg: '<svg data-retry="1"></svg>' };
      },
    };
    setMermaidLoader(async () => runtime);
    const result = await renderMermaid('flowchart LR\n  A --> B\nend', { theme: 'dark' });
    expect(result.error).toBe('');
    expect(document.getElementById(calls[0])).toBeNull();
    expect(document.getElementById(`d${calls[0]}`)).toBeNull();
  });

  it('相同源码的缓存结果每次使用都换独立 id，避免重复图 DOM id 冲突', async () => {
    let renders = 0;
    const runtime: MermaidInstance = {
      initialize() {},
      async render(id) {
        renders++;
        return {
          svg: `<svg id="${id}"><g id="${id}-A"></g><clipPath id="${id}-A-1"></clipPath></svg>`,
        };
      },
    };
    setMermaidLoader(async () => runtime);
    const source = 'flowchart LR\n  A --> B';
    const first = await renderMermaid(source, { theme: 'dark' });
    const second = await renderMermaid(source, { theme: 'dark' });
    expect(renders).toBe(1);
    const idOf = (svg: string) => svg.match(/<svg id="([^"]+)"/)?.[1];
    expect(idOf(second.svg)).not.toBe(idOf(first.svg));
    expect(second.svg).toContain(`${idOf(second.svg)}-A-1`);
    expect(second.svg).not.toContain(idOf(first.svg)!);
  });
});
