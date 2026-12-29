import { createEffect, onCleanup, onMount } from "solid-js";
import { basicSetup } from "codemirror";
import { Compartment, EditorState, type Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { tags } from "@lezer/highlight";
import { markdown } from "@codemirror/lang-markdown";
import { json } from "@codemirror/lang-json";
import { javascript } from "@codemirror/lang-javascript";

const owoHighlightStyle = HighlightStyle.define([
  { tag: [tags.keyword], color: "var(--owo-syn-keyword)", fontWeight: "600" },
  { tag: [tags.string], color: "var(--owo-syn-string)" },
  { tag: [tags.number, tags.bool, tags.null], color: "var(--owo-syn-number)" },
  { tag: [tags.comment, tags.lineComment, tags.blockComment, tags.docComment], color: "var(--owo-syn-comment)", fontStyle: "italic" },
  {
    tag: [tags.variableName, tags.definition(tags.variableName), tags.function(tags.variableName)],
    color: "var(--owo-syn-name)",
  },
  { tag: [tags.typeName, tags.className], color: "var(--owo-syn-type)" },
  { tag: [tags.propertyName, tags.attributeName, tags.tagName], color: "var(--owo-syn-name)" },
  { tag: [tags.attributeValue], color: "var(--owo-syn-number)" },
  { tag: [tags.operator, tags.punctuation], color: "var(--owo-syn-punctuation)" },
  { tag: [tags.meta, tags.invalid], color: "var(--owo-syn-meta)" },
  { tag: [tags.heading, tags.strong], color: "var(--owo-text)", fontWeight: "700" },
  { tag: [tags.emphasis, tags.quote], color: "var(--owo-text)", fontStyle: "italic" },
  { tag: [tags.link, tags.url], color: "var(--owo-syn-name)", textDecoration: "underline" },
]);

const owoEditorTheme = EditorView.theme({
  "&": {
    height: "100%",
    backgroundColor: "transparent",
    color: "var(--owo-text)",
  },
  ".cm-scroller": {
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
    fontSize: "13px",
    lineHeight: "1.55",
  },
  ".cm-content": {
    caretColor: "var(--owo-text)",
    padding: "10px 0",
  },
  ".cm-gutters": {
    backgroundColor: "var(--owo-surface-2)",
    color: "var(--owo-muted)",
    borderRight: "1px solid var(--owo-border)",
  },
  ".cm-activeLine": {
    backgroundColor: "color-mix(in srgb, var(--owo-accent) 8%, transparent)",
  },
  ".cm-activeLineGutter": {
    backgroundColor: "color-mix(in srgb, var(--owo-accent) 12%, transparent)",
    color: "var(--owo-text)",
  },
  ".cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection": {
    backgroundColor: "color-mix(in srgb, var(--owo-accent) 30%, transparent)",
  },
  ".cm-cursor, .cm-dropCursor": {
    borderLeftColor: "var(--owo-text)",
  },
  "&.cm-focused": {
    outline: "none",
  },
});

function languageFor(path: string): { key: string; ext: Extension } {
  const file = path.toLowerCase();
  const dot = file.lastIndexOf(".");
  const ext = dot >= 0 ? file.slice(dot + 1) : "";
  if (ext === "md" || ext === "markdown" || ext === "mdx") {
    return { key: `markdown:${ext}`, ext: markdown() };
  }
  if (ext === "json" || ext === "jsonc") {
    return { key: "json", ext: json() };
  }
  if (ext === "js" || ext === "mjs" || ext === "cjs" || ext === "jsx") {
    return { key: `js:${ext}`, ext: javascript({ jsx: ext === "jsx" }) };
  }
  if (ext === "ts" || ext === "mts" || ext === "cts" || ext === "tsx") {
    return { key: `ts:${ext}`, ext: javascript({ jsx: ext === "tsx", typescript: true }) };
  }
  return { key: "plain", ext: [] };
}

export function CodeEditor(props: {
  path: string;
  value: string;
  onChange: (value: string) => void;
}) {
  let host: HTMLDivElement | undefined;
  let view: EditorView | undefined;
  let currentLanguage = "";
  const language = new Compartment();

  const applyValue = (value: string) => {
    if (!view) return;
    const current = view.state.doc.toString();
    if (value === current) return;
    view.dispatch({ changes: { from: 0, to: current.length, insert: value } });
  };

  onMount(() => {
    if (!host) return;
    const initialLanguage = languageFor(props.path);
    currentLanguage = initialLanguage.key;
    view = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: props.value,
        extensions: [
          basicSetup,
          EditorView.lineWrapping,
          owoEditorTheme,
          syntaxHighlighting(owoHighlightStyle),
          language.of(initialLanguage.ext),
          EditorView.updateListener.of((update) => {
            if (update.docChanged) props.onChange(update.state.doc.toString());
          }),
        ],
      }),
    });
  });

  createEffect(() => {
    const value = props.value;
    const nextLanguage = languageFor(props.path);
    if (!view) return;
    applyValue(value);
    if (nextLanguage.key !== currentLanguage) {
      currentLanguage = nextLanguage.key;
      view.dispatch({ effects: language.reconfigure(nextLanguage.ext) });
    }
  });

  onCleanup(() => {
    view?.destroy();
    view = undefined;
  });

  return <div ref={host} class="code-editor" />;
}
