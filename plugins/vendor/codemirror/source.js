
import { EditorView, keymap, highlightActiveLine, drawSelection, dropCursor, rectangularSelection, crosshairCursor, highlightSpecialChars, lineNumbers, highlightActiveLineGutter } from "@codemirror/view";
import { EditorState, Compartment } from "@codemirror/state";
import { defaultKeymap, history, historyKeymap, indentWithTab, indentMore, indentLess } from "@codemirror/commands";
import { searchKeymap, highlightSelectionMatches, search } from "@codemirror/search";
import { syntaxHighlighting, HighlightStyle, indentOnInput, bracketMatching, foldGutter, foldKeymap, StreamLanguage } from "@codemirror/language";
import { closeBrackets, closeBracketsKeymap, autocompletion, completionKeymap } from "@codemirror/autocomplete";
import { tags } from "@lezer/highlight";
import { javascript } from "@codemirror/lang-javascript";
import { json } from "@codemirror/lang-json";
import { markdown } from "@codemirror/lang-markdown";
import { python } from "@codemirror/lang-python";
import { go } from "@codemirror/lang-go";
import { rust } from "@codemirror/lang-rust";
import { java } from "@codemirror/lang-java";
import { cpp } from "@codemirror/lang-cpp";
import { css } from "@codemirror/lang-css";
import { html } from "@codemirror/lang-html";
import { xml } from "@codemirror/lang-xml";
import { sql } from "@codemirror/lang-sql";
import { yaml } from "@codemirror/lang-yaml";
import { php } from "@codemirror/lang-php";
import { shell } from "@codemirror/legacy-modes/mode/shell";
import { powerShell } from "@codemirror/legacy-modes/mode/powershell";
import { ruby } from "@codemirror/legacy-modes/mode/ruby";
import { perl } from "@codemirror/legacy-modes/mode/perl";
import { lua } from "@codemirror/legacy-modes/mode/lua";
import { r } from "@codemirror/legacy-modes/mode/r";
import { swift } from "@codemirror/legacy-modes/mode/swift";
import { cmake } from "@codemirror/legacy-modes/mode/cmake";
import { dockerFile } from "@codemirror/legacy-modes/mode/dockerfile";
import { groovy } from "@codemirror/legacy-modes/mode/groovy";
import { nginx } from "@codemirror/legacy-modes/mode/nginx";
import { properties } from "@codemirror/legacy-modes/mode/properties";
import { protobuf } from "@codemirror/legacy-modes/mode/protobuf";
import { toml } from "@codemirror/legacy-modes/mode/toml";
import { diff } from "@codemirror/legacy-modes/mode/diff";

const sonarHighlight = HighlightStyle.define([
  { tag: [tags.comment, tags.lineComment, tags.blockComment, tags.docComment], color: "var(--code-com)", fontStyle: "italic" },
  { tag: [tags.keyword, tags.controlKeyword, tags.operatorKeyword, tags.definitionKeyword, tags.moduleKeyword, tags.self, tags.modifier], color: "var(--code-kw)", fontWeight: "500" },
  { tag: [tags.string, tags.special(tags.string), tags.regexp, tags.character, tags.attributeValue], color: "var(--code-str)" },
  { tag: [tags.number, tags.bool, tags.null, tags.atom, tags.unit], color: "var(--code-num)" },
  { tag: [tags.function(tags.variableName), tags.function(tags.propertyName), tags.labelName], color: "var(--code-fn)" },
  { tag: [tags.typeName, tags.className, tags.namespace, tags.definition(tags.typeName)], color: "var(--code-type)" },
  { tag: [tags.propertyName, tags.attributeName, tags.variableName, tags.definition(tags.variableName)], color: "var(--code-var)" },
  { tag: [tags.tagName, tags.angleBracket], color: "var(--code-tag)" },
  { tag: [tags.meta, tags.annotation, tags.processingInstruction, tags.documentMeta], color: "var(--code-meta)" },
  { tag: [tags.invalid, tags.deleted], color: "var(--accent-danger)" },
  { tag: [tags.inserted], color: "var(--accent-success)" },
  { tag: [tags.heading], color: "var(--text-primary)", fontWeight: "600" },
  { tag: [tags.emphasis], fontStyle: "italic" },
  { tag: [tags.strong], fontWeight: "600" },
  { tag: [tags.link, tags.url], color: "var(--accent-info)" },
]);

const sonarTheme = EditorView.theme({
  "&": {
    height: "100%",
    backgroundColor: "var(--bg-canvas)",
    color: "var(--text-primary)",
    fontSize: "12.5px",
  },
  ".cm-scroller": {
    fontFamily: '"JetBrains Mono", "SF Mono", "DejaVu Sans Mono", ui-monospace, monospace',
    lineHeight: "1.62",
    overflow: "auto",
  },
  ".cm-content": { caretColor: "var(--accent-info)", padding: "8px 0" },
  ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--accent-info)" },
  ".cm-gutters": {
    backgroundColor: "var(--bg-canvas)",
    color: "var(--text-muted)",
    border: "none",
  },
  ".cm-lineNumbers .cm-gutterElement": { padding: "0 12px 0 6px", minWidth: "44px" },
  ".cm-activeLine": { backgroundColor: "var(--bg-hover)" },
  ".cm-activeLineGutter": { backgroundColor: "var(--bg-hover)", color: "var(--text-secondary)" },
  ".cm-selectionBackground, &.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-content ::selection": {
    backgroundColor: "rgba(76, 123, 240, 0.28)",
  },
  ".cm-focused": { outline: "none" },
  ".cm-panels": { backgroundColor: "var(--bg-sidebar)", color: "var(--text-primary)" },
  ".cm-panels.cm-panels-top": { borderBottom: "1px solid var(--border-subtle)" },
  ".cm-panels.cm-panels-bottom": { borderTop: "1px solid var(--border-subtle)" },
  ".cm-textfield": {
    backgroundColor: "var(--bg-input)",
    color: "var(--text-primary)",
    border: "1px solid var(--border-default)",
    borderRadius: "5px",
    padding: "2px 6px",
  },
  ".cm-button": {
    backgroundColor: "var(--bg-active)",
    color: "var(--text-primary)",
    backgroundImage: "none",
    border: "1px solid var(--border-default)",
    borderRadius: "5px",
  },
  ".cm-searchMatch": { backgroundColor: "rgba(212, 167, 44, 0.35)" },
  ".cm-searchMatch.cm-searchMatch-selected": { backgroundColor: "var(--accent-info)", color: "#fff" },
  ".cm-tooltip": {
    backgroundColor: "var(--bg-elevated)",
    color: "var(--text-primary)",
    border: "1px solid var(--border-strong)",
  },
  ".cm-tooltip-autocomplete ul li[aria-selected]": { backgroundColor: "var(--bg-active)", color: "var(--text-primary)" },
  ".cm-foldGutter .cm-gutterElement": { color: "var(--text-muted)" },
  ".cm-matchingBracket": { backgroundColor: "rgba(76, 123, 240, 0.22)", outline: "1px solid rgba(76, 123, 240, 0.45)" },
  ".cm-selectionMatch": { backgroundColor: "rgba(212, 167, 44, 0.22)" },
}, { dark: true });

function languageExtension(name) {
  const lang = String(name || "").toLowerCase();
  switch (lang) {
    case "go": return go();
    case "rust": return rust();
    case "typescript": return javascript({ typescript: true });
    case "tsx": return javascript({ typescript: true, jsx: true });
    case "javascript": return javascript();
    case "jsx": return javascript({ jsx: true });
    case "python": return python();
    case "java": return java();
    case "c":
    case "cpp":
    case "csharp":
      return cpp();
    case "css":
    case "scss":
    case "less":
      return css();
    case "html":
    case "vue":
    case "svelte":
      return html();
    case "xml":
    case "xsl":
      return xml();
    case "json":
      return json();
    case "markdown":
      return markdown();
    case "sql":
      return sql();
    case "yaml":
      return yaml();
    case "php":
      return php();
    case "bash":
    case "shell":
    case "zsh":
      return StreamLanguage.define(shell);
    case "powershell":
      return StreamLanguage.define(powerShell);
    case "ruby":
      return StreamLanguage.define(ruby);
    case "perl":
      return StreamLanguage.define(perl);
    case "lua":
      return StreamLanguage.define(lua);
    case "r":
      return StreamLanguage.define(r);
    case "swift":
      return StreamLanguage.define(swift);
    case "cmake":
      return StreamLanguage.define(cmake);
    case "dockerfile":
      return StreamLanguage.define(dockerFile);
    case "groovy":
    case "gradle":
      return StreamLanguage.define(groovy);
    case "nginx":
      return StreamLanguage.define(nginx);
    case "properties":
    case "ini":
      return StreamLanguage.define(properties);
    case "protobuf":
      return StreamLanguage.define(protobuf);
    case "toml":
      return StreamLanguage.define(toml);
    case "diff":
      return StreamLanguage.define(diff);
    default:
      return [];
  }
}

function create(opts) {
  opts = opts || {};
  const parent = opts.parent;
  if (!parent) throw new Error("SonarCodeMirror.create: parent required");
  const wrapComp = new Compartment();
  const langComp = new Compartment();
  let lastValue = String(opts.doc || "");

  const updateListener = EditorView.updateListener.of((v) => {
    if (!v.docChanged) return;
    const value = v.state.doc.toString();
    if (value === lastValue) return;
    lastValue = value;
    if (typeof opts.onChange === "function") opts.onChange(value);
  });

  const saveKey = keymap.of([{
    key: "Mod-s",
    preventDefault: true,
    run: () => {
      if (typeof opts.onSave === "function") opts.onSave();
      return true;
    },
  }]);

  const extensions = [
    lineNumbers(),
    highlightActiveLineGutter(),
    highlightSpecialChars(),
    history(),
    foldGutter(),
    drawSelection(),
    dropCursor(),
    EditorState.allowMultipleSelections.of(true),
    indentOnInput(),
    bracketMatching(),
    closeBrackets(),
    autocompletion({ activateOnTyping: false }),
    rectangularSelection(),
    crosshairCursor(),
    highlightActiveLine(),
    highlightSelectionMatches(),
    search({ top: true }),
    keymap.of([
      ...closeBracketsKeymap,
      ...defaultKeymap,
      ...searchKeymap,
      ...historyKeymap,
      ...foldKeymap,
      ...completionKeymap,
      indentWithTab,
    ]),
    saveKey,
    syntaxHighlighting(sonarHighlight),
    sonarTheme,
    wrapComp.of(opts.wrap ? EditorView.lineWrapping : []),
    langComp.of(languageExtension(opts.language)),
    updateListener,
  ];

  const state = EditorState.create({ doc: lastValue, extensions });
  const view = new EditorView({ state, parent });

  return {
    view,
    getValue() { return view.state.doc.toString(); },
    setValue(text) {
      const value = String(text == null ? "" : text);
      lastValue = value;
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } });
    },
    focus() { view.focus(); },
    setWrap(on) {
      view.dispatch({ effects: wrapComp.reconfigure(on ? EditorView.lineWrapping : []) });
    },
    setLanguage(name) {
      view.dispatch({ effects: langComp.reconfigure(languageExtension(name)) });
    },
    destroy() { view.destroy(); },
  };
}

window.SonarCodeMirror = { create };
