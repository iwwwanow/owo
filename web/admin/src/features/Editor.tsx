import { Show, createSignal, on, onCleanup, onMount } from "solid-js";
import { adminApi, describeError, errorStatus } from "../api";
import { formatBytes, formatDate } from "../lib/format";
import { ConfirmDialog } from "../components/Modal";
import { Icon } from "../components/Icon";
import { pushToast } from "../components/Toast";
import { CodeEditor } from "./CodeEditor";

type OpenedFile = {
  path: string;
  size: number;
  mtime: string;
};

export function Editor(props: {
  path: string;
  onBack: () => void;
  onPreview: (path: string) => void;
}) {
  const [file, setFile] = createSignal<OpenedFile | null>(null);
  const [content, setContent] = createSignal("");
  const [savedContent, setSavedContent] = createSignal("");
  const [loading, setLoading] = createSignal(true);
  const [loadError, setLoadError] = createSignal<unknown>(null);
  const [saveError, setSaveError] = createSignal<string | null>(null);
  const [saveErrorStatus, setSaveErrorStatus] = createSignal<number | null>(null);
  const [saving, setSaving] = createSignal(false);
  const [savedAt, setSavedAt] = createSignal<string | null>(null);
  const [confirmDiscard, setConfirmDiscard] = createSignal(false);

  let loadSeq = 0;
  const dirty = () => file() !== null && content() !== savedContent();
  const loadErrorCode = () => errorStatus(loadError());

  async function loadFile(path: string) {
    const seq = ++loadSeq;
    setLoading(true);
    setLoadError(null);
    setSaveError(null);
    setSaveErrorStatus(null);
    setFile(null);
    try {
      const res = await adminApi.readFile(path);
      if (seq !== loadSeq) return;
      setContent(res.content);
      setSavedContent(res.content);
      setFile({ path: res.path || path, size: res.size, mtime: res.mtime });
      setSavedAt(null);
    } catch (err) {
      if (seq !== loadSeq) return;
      setLoadError(err);
    } finally {
      if (seq === loadSeq) setLoading(false);
    }
  }

  async function reloadFromServer() {
    await loadFile(props.path);
    if (!loadError()) pushToast("info", "Reloaded the file from the server.");
  }

  async function save() {
    const current = file();
    if (!current || saving() || loading()) return;
    if (!dirty()) {
      pushToast("info", "No changes to save.");
      return;
    }
    const payload = content();
    setSaving(true);
    setSaveError(null);
    setSaveErrorStatus(null);
    try {
      const res = await adminApi.saveFile({
        path: current.path,
        content: payload,
        expectedMtime: current.mtime,
        expectedSize: current.size,
      });
      setFile({ path: res.path || current.path, size: res.size, mtime: res.mtime });
      setSavedContent(payload);
      setSavedAt(new Date().toLocaleTimeString());
      pushToast("success", `Saved ${res.path || current.path}`);
    } catch (err) {
      setSaveError(describeError(err));
      setSaveErrorStatus(errorStatus(err));
      pushToast("error", "Save failed. Your text is still in the editor.");
    } finally {
      setSaving(false);
    }
  }

  function requestBack() {
    if (dirty()) {
      setConfirmDiscard(true);
      return;
    }
    props.onBack();
  }

  function handleKeyDown(event: KeyboardEvent) {
    if (
      (event.ctrlKey || event.metaKey) &&
      !event.altKey &&
      !event.shiftKey &&
      event.key.toLowerCase() === "s"
    ) {
      event.preventDefault();
      if (!confirmDiscard()) void save();
    }
  }

  onMount(() => {
    void loadFile(props.path);
    window.addEventListener("keydown", handleKeyDown);
  });
  onCleanup(() => window.removeEventListener("keydown", handleKeyDown));

  createEffect(
    on(
      () => props.path,
      (current, previous) => {
        if (previous !== undefined && current !== previous) void loadFile(current);
      },
      { defer: true },
    ),
  );

  return (
    <section class="space-y-3" aria-label="File editor">
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="btn btn-ghost btn-sm" onClick={requestBack}>
          <Icon name="arrow-left" />
          Files
        </button>
        <div class="min-w-0 flex-1">
          <div class="font-semibold break-all">{props.path}</div>
          <div class="hint flex flex-wrap items-center gap-x-3 gap-y-1">
            <Show when={dirty()}>
              <span class="badge badge-warn">Unsaved changes</span>
            </Show>
            <Show when={file()}>
              {(opened) => (
                <>
                  <span>{formatBytes(opened().size)}</span>
                  <span>Modified {formatDate(opened().mtime)}</span>
                </>
              )}
            </Show>
            <Show when={savedAt()}>
              {(time) => <span class="text-[var(--owo-ok)]">Saved at {time()}</span>}
            </Show>
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="btn btn-sm"
            onClick={() => props.onPreview(file()?.path ?? props.path)}
            disabled={loading() || loadError() !== null}
          >
            <Icon name="eye" />
            Preview
          </button>
          <a class="btn btn-sm" href={adminApi.downloadUrl(props.path)} download>
            <Icon name="download" />
            Download
          </a>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            onClick={() => void save()}
            disabled={!dirty() || saving() || loading() || loadError() !== null}
          >
            <Show when={saving()} fallback={<Icon name="save" />}>
              <span class="spinner" aria-hidden="true" />
            </Show>
            {saving() ? "Saving…" : "Save"}
          </button>
        </div>
      </div>

      <Show when={loading()}>
        <div class="panel flex items-center gap-2 p-5 text-[var(--owo-muted)]" role="status">
          <span class="spinner" aria-hidden="true" />
          Loading file…
        </div>
      </Show>

      <Show when={!loading() && loadError() !== null}>
        <div class="panel space-y-3 p-4">
          <div class="alert alert-danger" role="alert">
            <strong>Could not open this file.</strong>{" "}
            <span class="break-words">{describeError(loadError())}</span>
          </div>
          <Show when={loadErrorCode() === 413}>
            <p class="hint">
              This file is larger than the editor limit. Download it to inspect or edit it locally.
            </p>
          </Show>
          <Show when={loadErrorCode() === 400}>
            <p class="hint">
              The file may be binary or not a regular file. You can download it instead.
            </p>
          </Show>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn btn-sm" onClick={() => void loadFile(props.path)}>
              <Icon name="refresh" />
              Retry
            </button>
            <a class="btn btn-sm" href={adminApi.downloadUrl(props.path)} download>
              <Icon name="download" />
              Download file
            </a>
            <button type="button" class="btn btn-ghost btn-sm" onClick={props.onBack}>
              Back to files
            </button>
          </div>
        </div>
      </Show>

      <Show when={file()}>
        {(opened) => (
          <div class="space-y-3">
            <Show when={saveError()}>
              {(message) => (
                <div class="alert alert-danger space-y-2" role="alert">
                  <div class="flex flex-wrap items-start justify-between gap-2">
                    <div class="min-w-0 flex-1 break-words">
                      <strong>Save failed.</strong> {message()}
                      <div class="mt-1 text-xs opacity-80">
                        Your text is still in the editor and has not been replaced.
                      </div>
                      <Show when={saveErrorStatus() === 409}>
                        <div class="mt-1 text-xs">
                          The file was changed on the server. Reload to see the latest version before
                          saving again; reloading discards your current edits.
                        </div>
                      </Show>
                      <Show when={saveErrorStatus() === 413}>
                        <div class="mt-1 text-xs">
                          The content exceeds the server file-size limit. Shorten it or download and
                          edit the file locally.
                        </div>
                      </Show>
                    </div>
                    <div class="flex flex-wrap gap-2">
                      <button type="button" class="btn btn-sm" onClick={() => void reloadFromServer()}>
                        Reload from server
                      </button>
                      <button
                        type="button"
                        class="btn btn-sm"
                        onClick={() => {
                          setSaveError(null);
                          setSaveErrorStatus(null);
                        }}
                      >
                        Dismiss
                      </button>
                    </div>
                  </div>
                </div>
              )}
            </Show>
            <div class="editor-shell">
              <CodeEditor path={opened().path} value={content()} onChange={setContent} />
            </div>
          </div>
        )}
      </Show>

      <ConfirmDialog
        open={confirmDiscard()}
        onOpenChange={(open) => setConfirmDiscard(open)}
        title="Discard unsaved changes?"
        description={`You have unsaved edits in ${props.path}. Leaving the editor discards them.`}
        confirmLabel="Discard changes"
        danger
        onConfirm={() => {
          setConfirmDiscard(false);
          props.onBack();
        }}
      />
    </section>
  );
}
