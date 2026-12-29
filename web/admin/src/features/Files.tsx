import { For, Show, createMemo, createSignal, onCleanup, onMount } from "solid-js";
import { adminApi, ApiError, describeError, errorStatus } from "../api";
import type { FileEntry } from "../types";
import { dirname, joinPath, normalizeRel, relativePath } from "../lib/path";
import { formatBytes, formatDate } from "../lib/format";
import { Modal } from "../components/Modal";
import { Icon } from "../components/Icon";
import { pushToast } from "../components/Toast";
import { Editor } from "./Editor";
import { Preview } from "./Preview";

type PreviewState = {
  path: string;
  from: "browse" | "edit";
  canEdit: boolean;
};

type UploadStatus = "uploading" | "done" | "error" | "conflict";

type UploadItem = {
  id: string;
  name: string;
  path: string;
  progress: number;
  status: UploadStatus;
  error?: string;
};

type OverwriteRequest = {
  id: string;
  file: File;
  path: string;
};

function sortEntries(list: FileEntry[]): FileEntry[] {
  const rank = (type: FileEntry["type"]) => (type === "directory" ? 0 : type === "file" ? 1 : 2);
  return [...list].sort((a, b) => {
    const diff = rank(a.type) - rank(b.type);
    if (diff !== 0) return diff;
    return a.name.localeCompare(b.name, undefined, { sensitivity: "base", numeric: true });
  });
}

function entryIcon(entry: FileEntry) {
  if (entry.type === "directory") return "folder" as const;
  if (entry.type === "symlink") return "link" as const;
  return "file" as const;
}

function entryTypeLabel(entry: FileEntry): string {
  if (entry.type === "directory") return "directory";
  if (entry.type === "symlink") return "symlink";
  return "file";
}

export function Files() {
  const [currentPath, setCurrentPath] = createSignal("");
  const [entries, setEntries] = createSignal<FileEntry[]>([]);
  const [loadingDir, setLoadingDir] = createSignal(false);
  const [dirError, setDirError] = createSignal<string | null>(null);
  const [dirErrorStatus, setDirErrorStatus] = createSignal<number | null>(null);

  const [editorPath, setEditorPath] = createSignal<string | null>(null);
  const [preview, setPreview] = createSignal<PreviewState | null>(null);

  const [createKind, setCreateKind] = createSignal<"file" | "dir" | null>(null);
  const [createName, setCreateName] = createSignal("");
  const [createError, setCreateError] = createSignal<string | null>(null);
  const [createBusy, setCreateBusy] = createSignal(false);

  const [renameEntry, setRenameEntry] = createSignal<FileEntry | null>(null);
  const [renameValue, setRenameValue] = createSignal("");
  const [renameError, setRenameError] = createSignal<string | null>(null);
  const [renameBusy, setRenameBusy] = createSignal(false);

  const [deleteEntry, setDeleteEntry] = createSignal<FileEntry | null>(null);
  const [deleteRecursive, setDeleteRecursive] = createSignal(false);
  const [deleteError, setDeleteError] = createSignal<string | null>(null);
  const [deleteBusy, setDeleteBusy] = createSignal(false);

  const [aliasOpen, setAliasOpen] = createSignal(false);
  const [aliasPath, setAliasPath] = createSignal("");
  const [aliasTarget, setAliasTarget] = createSignal("");
  const [aliasError, setAliasError] = createSignal<string | null>(null);
  const [aliasBusy, setAliasBusy] = createSignal(false);
  const [aliasBrowsePath, setAliasBrowsePath] = createSignal("");
  const [aliasBrowseEntries, setAliasBrowseEntries] = createSignal<FileEntry[]>([]);
  const [aliasBrowseLoading, setAliasBrowseLoading] = createSignal(false);
  const [aliasBrowseError, setAliasBrowseError] = createSignal<string | null>(null);

  const [uploads, setUploads] = createSignal<UploadItem[]>([]);
  const [overwriteRequest, setOverwriteRequest] = createSignal<OverwriteRequest | null>(null);
  const [dragActive, setDragActive] = createSignal(false);

  let loadSeq = 0;
  let uploadCounter = 0;
  let aliasBrowseSeq = 0;
  let dragCounter = 0;
  let fileInput: HTMLInputElement | undefined;
  const uploadControllers = new Map<string, AbortController>();

  const crumbs = createMemo(() => {
    const parts = currentPath().split("/").filter(Boolean);
    const list: Array<{ label: string; path: string }> = [{ label: "uploads", path: "" }];
    let acc = "";
    for (const part of parts) {
      acc = acc ? `${acc}/${part}` : part;
      list.push({ label: part, path: acc });
    }
    return list;
  });

  const createTarget = () => joinPath(currentPath(), createName()) || "—";

  const aliasServerTarget = createMemo(() => {
    const alias = normalizeRel(aliasPath());
    const target = normalizeRel(aliasTarget());
    if (!alias || !target) return "";
    return relativePath(dirname(alias), target);
  });

  async function loadDir(path: string) {
    const seq = ++loadSeq;
    setLoadingDir(true);
    setDirError(null);
    setDirErrorStatus(null);
    try {
      const res = await adminApi.listFiles(path);
      if (seq !== loadSeq) return;
      setEntries(sortEntries(res.entries ?? []));
      const resolved = typeof res.path === "string" ? normalizeRel(res.path) : normalizeRel(path);
      if (resolved !== currentPath()) setCurrentPath(resolved);
    } catch (err) {
      if (seq !== loadSeq) return;
      setEntries([]);
      setDirError(describeError(err));
      setDirErrorStatus(errorStatus(err));
    } finally {
      if (seq === loadSeq) setLoadingDir(false);
    }
  }

  function openDir(path: string) {
    const target = normalizeRel(path);
    setCurrentPath(target);
    setEntries([]);
    void loadDir(target);
  }

  function refresh() {
    void loadDir(currentPath());
  }

  function handleKeyDown(event: KeyboardEvent) {
    if (event.key === "Escape" && dragActive()) setDragActive(false);
  }

  onMount(() => {
    void loadDir("");
    window.addEventListener("keydown", handleKeyDown);
  });
  onCleanup(() => {
    window.removeEventListener("keydown", handleKeyDown);
    for (const controller of uploadControllers.values()) controller.abort();
  });

  function openEditor(path: string) {
    setPreview(null);
    setEditorPath(path);
  }

  function closeEditor() {
    setEditorPath(null);
    setPreview(null);
    void loadDir(currentPath());
  }

  function openPreview(path: string, from: "browse" | "edit", canEdit: boolean) {
    setPreview({ path, from, canEdit });
  }

  function closePreview() {
    const state = preview();
    setPreview(null);
    if (!state || state.from !== "edit" || !editorPath()) void loadDir(currentPath());
  }

  function openEntry(entry: FileEntry) {
    if (entry.type === "directory") {
      openDir(entry.path);
      return;
    }
    if (entry.type === "symlink") {
      if (entry.broken || entry.external) return;
      openPreview(entry.path, "browse", false);
      return;
    }
    openEditor(entry.path);
  }

  function openCreate(kind: "file" | "dir") {
    setCreateName("");
    setCreateError(null);
    setCreateKind(kind);
  }

  async function submitCreate(event: Event) {
    event.preventDefault();
    const kind = createKind();
    if (!kind || createBusy()) return;
    const target = joinPath(currentPath(), createName());
    if (!target) {
      setCreateError("Enter a name or a relative path.");
      return;
    }
    setCreateBusy(true);
    setCreateError(null);
    try {
      if (kind === "file") await adminApi.createFile(target, "");
      else await adminApi.makeDirectory(target);
      pushToast("success", kind === "file" ? `Created file ${target}` : `Created directory ${target}`);
      setCreateKind(null);
      await loadDir(currentPath());
    } catch (err) {
      setCreateError(describeError(err));
    } finally {
      setCreateBusy(false);
    }
  }

  function openRename(entry: FileEntry) {
    setRenameEntry(entry);
    setRenameValue(entry.path);
    setRenameError(null);
  }

  async function submitRename(event: Event) {
    event.preventDefault();
    const entry = renameEntry();
    if (!entry || renameBusy()) return;
    const target = normalizeRel(renameValue());
    if (!target) {
      setRenameError("Enter a new path.");
      return;
    }
    if (target === entry.path) {
      setRenameEntry(null);
      return;
    }
    setRenameBusy(true);
    setRenameError(null);
    try {
      await adminApi.renamePath(entry.path, target);
      pushToast("success", `Renamed ${entry.path} to ${target}`);
      setRenameEntry(null);
      await loadDir(currentPath());
    } catch (err) {
      setRenameError(describeError(err));
    } finally {
      setRenameBusy(false);
    }
  }

  function openDelete(entry: FileEntry) {
    setDeleteEntry(entry);
    setDeleteRecursive(false);
    setDeleteError(null);
  }

  async function confirmDelete() {
    const entry = deleteEntry();
    if (!entry || deleteBusy()) return;
    setDeleteBusy(true);
    setDeleteError(null);
    try {
      if (entry.type === "symlink") {
        await adminApi.deleteSymlink(entry.path);
        pushToast("success", `Removed alias ${entry.path}`);
      } else {
        await adminApi.deletePath(entry.path, entry.type === "directory" ? deleteRecursive() : false);
        pushToast("success", `Deleted ${entry.path}`);
      }
      setDeleteEntry(null);
      await loadDir(currentPath());
    } catch (err) {
      let message = describeError(err);
      if (
        entry.type === "directory" &&
        errorStatus(err) === 409 &&
        !deleteRecursive()
      ) {
        message = `${message} Tick “Delete recursively” to remove a non-empty directory.`;
      }
      setDeleteError(message);
    } finally {
      setDeleteBusy(false);
    }
  }

  async function loadAliasBrowse(path: string) {
    const token = ++aliasBrowseSeq;
    const target = normalizeRel(path);
    setAliasBrowsePath(target);
    setAliasBrowseLoading(true);
    setAliasBrowseError(null);
    try {
      const res = await adminApi.listFiles(target);
      if (token !== aliasBrowseSeq) return;
      setAliasBrowseEntries(sortEntries(res.entries ?? []));
    } catch (err) {
      if (token !== aliasBrowseSeq) return;
      setAliasBrowseEntries([]);
      setAliasBrowseError(describeError(err));
    } finally {
      if (token === aliasBrowseSeq) setAliasBrowseLoading(false);
    }
  }

  function openAlias() {
    setAliasPath(currentPath() ? `${currentPath()}/` : "");
    setAliasTarget("");
    setAliasError(null);
    setAliasOpen(true);
    void loadAliasBrowse("");
  }

  function chooseAliasTarget(path: string) {
    setAliasTarget(normalizeRel(path));
  }

  async function submitAlias(event: Event) {
    event.preventDefault();
    if (aliasBusy()) return;
    const alias = normalizeRel(aliasPath());
    const target = normalizeRel(aliasTarget());
    if (!alias) {
      setAliasError("Enter the alias path inside uploads.");
      return;
    }
    if (!target) {
      setAliasError("Enter or choose a target path inside uploads.");
      return;
    }
    setAliasBusy(true);
    setAliasError(null);
    try {
      const res = await adminApi.createSymlink(alias, target);
      pushToast("success", `Created alias ${res.path || alias} → ${res.target || target}`);
      setAliasOpen(false);
      await loadDir(currentPath());
    } catch (err) {
      setAliasError(describeError(err));
    } finally {
      setAliasBusy(false);
    }
  }

  function updateUpload(id: string, patch: Partial<UploadItem>) {
    setUploads((items) => items.map((item) => (item.id === id ? { ...item, ...patch } : item)));
  }

  async function uploadOne(file: File, overwrite: boolean, existingId?: string) {
    const id = existingId ?? `upload-${++uploadCounter}`;
    const targetPath = joinPath(currentPath(), file.name);
    if (!existingId) {
      setUploads((items) => [
        ...items.slice(-5),
        { id, name: file.name, path: targetPath, progress: 0, status: "uploading" },
      ]);
    } else {
      updateUpload(id, { progress: 0, status: "uploading", error: undefined });
    }
    const controller = new AbortController();
    uploadControllers.set(id, controller);
    try {
      const res = await adminApi.uploadFile(
        targetPath,
        file,
        overwrite,
        (loaded, total) => {
          updateUpload(id, { progress: total > 0 ? Math.round((loaded / total) * 100) : 0 });
        },
        controller.signal,
      );
      updateUpload(id, { progress: 100, status: "done", error: undefined });
      pushToast("success", `Uploaded ${res.path || targetPath}`);
      if (dirname(normalizeRel(res.path || targetPath)) === currentPath()) {
        void loadDir(currentPath());
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 409 && !overwrite) {
        updateUpload(id, { status: "conflict", error: "A file with this name already exists." });
        setOverwriteRequest({ id, file, path: targetPath });
      } else {
        const message = describeError(err);
        updateUpload(id, { status: "error", error: message });
        if (message !== "Upload cancelled.") {
          pushToast("error", `Upload failed for ${file.name}: ${message}`);
        }
      }
    } finally {
      uploadControllers.delete(id);
    }
  }

  function handleFiles(files: File[]) {
    for (const file of files) void uploadOne(file, false);
  }

  function cancelOverwrite() {
    const request = overwriteRequest();
    if (request) {
      updateUpload(request.id, { status: "error", error: "Skipped: file already exists." });
    }
    setOverwriteRequest(null);
  }

  function confirmOverwrite() {
    const request = overwriteRequest();
    if (!request) return;
    setOverwriteRequest(null);
    void uploadOne(request.file, true, request.id);
  }

  function cancelUpload(id: string) {
    uploadControllers.get(id)?.abort();
  }

  function clearFinishedUploads() {
    setUploads((items) => items.filter((item) => item.status === "uploading" || item.status === "conflict"));
  }

  function handleDragEnter(event: DragEvent) {
    if (!event.dataTransfer?.types.includes("Files")) return;
    event.preventDefault();
    dragCounter++;
    setDragActive(true);
  }

  function handleDragOver(event: DragEvent) {
    if (!event.dataTransfer?.types.includes("Files")) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "copy";
    setDragActive(true);
  }

  function handleDragLeave(event: DragEvent) {
    if (!event.dataTransfer?.types.includes("Files")) return;
    dragCounter = Math.max(0, dragCounter - 1);
    if (dragCounter === 0) setDragActive(false);
  }

  function handleDrop(event: DragEvent) {
    event.preventDefault();
    dragCounter = 0;
    setDragActive(false);
    const dropped = event.dataTransfer?.files;
    if (dropped && dropped.length > 0) handleFiles(Array.from(dropped));
  }

  return (
    <div class="space-y-3">
      <Show when={preview()}>
        {(state) => (
          <Preview
            path={state().path}
            onBack={closePreview}
            onEdit={
              state().canEdit && state().from === "browse"
                ? (path) => openEditor(path)
                : undefined
            }
          />
        )}
      </Show>

      <Show when={editorPath()}>
        <div classList={{ hidden: preview() !== null }}>
          <Editor
            path={editorPath() ?? ""}
            onBack={closeEditor}
            onPreview={(path) => openPreview(path, "edit", true)}
          />
        </div>
      </Show>

      <Show when={!preview() && !editorPath()}>
        <section class="space-y-3" aria-label="Files">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <nav aria-label="Breadcrumb" class="min-w-0">
              <ol class="flex flex-wrap items-center gap-0.5">
                <For each={crumbs()}>
                  {(crumb, index) => (
                    <li class="flex items-center gap-0.5">
                      <Show when={index() > 0}>
                        <Icon name="chevron-right" class="text-[var(--owo-muted)]" size={14} />
                      </Show>
                      <button
                        type="button"
                        class="btn btn-ghost btn-sm max-w-[min(60vw,18rem)] truncate"
                        aria-current={index() === crumbs().length - 1 ? "page" : undefined}
                        onClick={() => {
                          openDir(crumb.path);
                        }}
                      >
                        <Icon name="folder" size={14} />
                        <span class="truncate">{crumb.label}</span>
                      </button>
                    </li>
                  )}
                </For>
              </ol>
            </nav>
            <div class="flex flex-wrap items-center gap-2">
              <button type="button" class="btn btn-sm" onClick={() => openCreate("file")}>
                <Icon name="plus" />
                New file
              </button>
              <button type="button" class="btn btn-sm" onClick={() => openCreate("dir")}>
                <Icon name="folder-plus" />
                New folder
              </button>
              <button type="button" class="btn btn-sm" onClick={openAlias}>
                <Icon name="link-plus" />
                New alias
              </button>
              <button type="button" class="btn btn-sm" onClick={() => fileInput?.click()}>
                <Icon name="upload" />
                Upload
              </button>
              <button
                type="button"
                class="btn btn-sm btn-ghost"
                onClick={refresh}
                disabled={loadingDir()}
                aria-label="Refresh directory"
                title="Refresh directory"
              >
                <Show when={loadingDir()} fallback={<Icon name="refresh" />}>
                  <span class="spinner" aria-hidden="true" />
                </Show>
                Refresh
              </button>
              <input
                ref={fileInput}
                type="file"
                multiple
                class="hidden"
                onChange={(event) => {
                  const input = event.currentTarget;
                  if (input.files && input.files.length > 0) handleFiles(Array.from(input.files));
                  input.value = "";
                }}
              />
            </div>
          </div>

          <div class="hint flex flex-wrap items-center gap-x-3 gap-y-1">
            <span>
              Current directory: <span class="mono">uploads/{currentPath()}</span>
            </span>
            <span>Drag and drop files here to upload, or use the Upload button.</span>
          </div>

          <Show when={uploads().length > 0}>
            <div class="panel space-y-2 p-3" aria-label="Upload queue">
              <div class="flex items-center justify-between gap-2">
                <div class="text-sm font-semibold">Uploads</div>
                <button type="button" class="btn btn-ghost btn-sm" onClick={clearFinishedUploads}>
                  Clear finished
                </button>
              </div>
              <For each={uploads()}>
                {(item) => (
                  <div class="space-y-1">
                    <div class="flex items-center gap-2 text-xs">
                      <Icon
                        name={
                          item.status === "done"
                            ? "check"
                            : item.status === "error" || item.status === "conflict"
                              ? "alert"
                              : "upload"
                        }
                        size={14}
                        class={
                          item.status === "done"
                            ? "shrink-0 text-[var(--owo-ok)]"
                            : item.status === "error" || item.status === "conflict"
                              ? "shrink-0 text-[var(--owo-danger)]"
                              : "shrink-0 text-[var(--owo-accent)]"
                        }
                      />
                      <span class="min-w-0 flex-1 truncate" title={item.path}>
                        {item.name}
                      </span>
                      <span class="text-[var(--owo-muted)]">
                        {item.status === "uploading"
                          ? `${item.progress}%`
                          : item.status === "done"
                            ? "Done"
                            : item.status === "conflict"
                              ? "Exists"
                              : "Failed"}
                      </span>
                      <Show when={item.status === "uploading"}>
                        <button
                          type="button"
                          class="icon-btn h-6 w-6"
                          aria-label={`Cancel upload of ${item.name}`}
                          title="Cancel upload"
                          onClick={() => cancelUpload(item.id)}
                        >
                          <Icon name="close" size={13} />
                        </button>
                      </Show>
                    </div>
                    <Show when={item.status === "uploading"}>
                      <div
                        class="progress-track"
                        role="progressbar"
                        aria-label={`Upload progress for ${item.name}`}
                        aria-valuemin="0"
                        aria-valuemax="100"
                        aria-valuenow={item.progress}
                      >
                        <div class="progress-bar" style={{ width: `${item.progress}%` }} />
                      </div>
                    </Show>
                    <Show when={item.error}>
                      <div class="break-words text-xs text-[var(--owo-danger)]">{item.error}</div>
                    </Show>
                  </div>
                )}
              </For>
            </div>
          </Show>

          <div
            class="panel relative"
            onDragEnter={handleDragEnter}
            onDragOver={handleDragOver}
            onDragLeave={handleDragLeave}
            onDrop={handleDrop}
          >
            <Show when={dragActive()}>
              <div class="drop-overlay">Drop files to upload to uploads/{currentPath()}</div>
            </Show>

            <Show when={loadingDir()}>
              <div class="flex items-center gap-2 p-6 text-[var(--owo-muted)]" role="status">
                <span class="spinner" aria-hidden="true" />
                Loading directory…
              </div>
            </Show>

            <Show when={!loadingDir() && dirError()}>
              <div class="space-y-3 p-4">
                <div class="alert alert-danger" role="alert">
                  <strong>Could not load this directory.</strong>{" "}
                  <span class="break-words">{dirError()}</span>
                </div>
                <Show when={dirErrorStatus() === 401 || dirErrorStatus() === 403}>
                  <p class="hint">Check that the admin panel is allowed to access the files API.</p>
                </Show>
                <div class="flex flex-wrap gap-2">
                  <button type="button" class="btn btn-sm" onClick={refresh}>
                    <Icon name="refresh" />
                    Retry
                  </button>
                  <Show when={currentPath()}>
                    <button
                      type="button"
                      class="btn btn-ghost btn-sm"
                      onClick={() => openDir(dirname(currentPath()))}
                    >
                      <Icon name="arrow-left" />
                      Parent directory
                    </button>
                  </Show>
                </div>
              </div>
            </Show>

            <Show when={!loadingDir() && !dirError() && entries().length === 0}>
              <div class="p-8 text-center text-[var(--owo-muted)]">
                <Icon name="folder" size={28} class="mx-auto mb-2 opacity-60" />
                <div class="font-medium text-[var(--owo-text)]">This directory is empty</div>
                <div class="hint mt-1">Create a file or folder, or upload files here.</div>
              </div>
            </Show>

            <Show when={!loadingDir() && !dirError() && entries().length > 0}>
              <ul class="p-1.5" aria-label={`Entries in uploads/${currentPath()}`}>
                <For each={entries()}>
                  {(entry) => {
                    const isBrokenLink = entry.type === "symlink" && Boolean(entry.broken || entry.external);
                    return (
                      <li class="file-row">
                        <div class="flex min-w-0 items-start gap-2">
                          <Icon
                            name={entryIcon(entry)}
                            size={18}
                            class={
                              entry.type === "directory"
                                ? "mt-0.5 shrink-0 text-[var(--owo-accent)]"
                                : entry.type === "symlink"
                                  ? "mt-0.5 shrink-0 text-[var(--owo-warn)]"
                                  : "mt-0.5 shrink-0 text-[var(--owo-muted)]"
                            }
                          />
                          <div class="min-w-0 flex-1">
                            <button
                              type="button"
                              class="max-w-full break-all text-left font-medium hover:underline disabled:cursor-not-allowed disabled:opacity-70 disabled:no-underline"
                              onClick={() => openEntry(entry)}
                              disabled={isBrokenLink}
                              title={
                                entry.type === "directory"
                                  ? `Open directory ${entry.name}`
                                  : entry.type === "symlink"
                                    ? isBrokenLink
                                      ? "Alias is broken or points outside uploads"
                                      : `Preview alias ${entry.name}`
                                    : `Edit file ${entry.name}`
                              }
                            >
                              {entry.name}
                            </button>
                            <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-[var(--owo-muted)]">
                              <span class="badge">{entryTypeLabel(entry)}</span>
                              <Show when={entry.type !== "directory" && entry.size !== undefined}>
                                <span>{formatBytes(entry.size)}</span>
                              </Show>
                              <Show when={entry.mtime}>
                                <span>Modified {formatDate(entry.mtime)}</span>
                              </Show>
                              <Show when={entry.type === "symlink"}>
                                <span class="inline-flex min-w-0 items-center gap-1">
                                  <span aria-hidden="true">→</span>
                                  <span class="mono break-all text-[var(--owo-text)]">
                                    {entry.symlinkTarget || "unknown target"}
                                  </span>
                                </span>
                              </Show>
                              <Show when={entry.broken}>
                                <span class="badge badge-danger">
                                  <Icon name="alert" size={11} />
                                  broken
                                </span>
                              </Show>
                              <Show when={entry.external}>
                                <span class="badge badge-warn">
                                  <Icon name="alert" size={11} />
                                  external
                                </span>
                              </Show>
                            </div>
                            <Show when={isBrokenLink}>
                              <div class="mt-1 text-xs text-[var(--owo-warn)]">
                                {entry.broken
                                  ? "This alias target is missing. You can remove the alias without touching the target path."
                                  : "This alias points outside the allowed uploads root and cannot be previewed or edited."}
                              </div>
                            </Show>
                          </div>
                        </div>

                        <div class="flex flex-wrap items-center justify-end gap-1">
                          <Show when={entry.type === "directory"}>
                            <button
                              type="button"
                              class="btn btn-sm"
                              onClick={() => openDir(entry.path)}
                            >
                              <Icon name="folder" />
                              Open
                            </button>
                          </Show>
                          <Show when={entry.type === "file"}>
                            <button
                              type="button"
                              class="icon-btn"
                              aria-label={`Edit ${entry.name}`}
                              title="Edit file"
                              onClick={() => openEditor(entry.path)}
                            >
                              <Icon name="edit" />
                            </button>
                            <button
                              type="button"
                              class="icon-btn"
                              aria-label={`Preview ${entry.name}`}
                              title="Preview page"
                              onClick={() => openPreview(entry.path, "browse", true)}
                            >
                              <Icon name="eye" />
                            </button>
                            <a
                              class="icon-btn"
                              href={adminApi.downloadUrl(entry.path)}
                              download
                              aria-label={`Download ${entry.name}`}
                              title="Download file"
                            >
                              <Icon name="download" />
                            </a>
                          </Show>
                          <Show when={entry.type === "symlink"}>
                            <button
                              type="button"
                              class="icon-btn"
                              aria-label={`Preview alias ${entry.name}`}
                              title={isBrokenLink ? "Broken or external alias cannot be previewed" : "Preview alias"}
                              disabled={isBrokenLink}
                              onClick={() => openPreview(entry.path, "browse", false)}
                            >
                              <Icon name="eye" />
                            </button>
                            <button
                              type="button"
                              class="btn btn-sm"
                              aria-label={`Delete alias ${entry.name}`}
                              title="Delete alias only; the target is not touched"
                              onClick={() => openDelete(entry)}
                            >
                              <Icon name="trash" />
                              Delete alias
                            </button>
                          </Show>
                          <button
                            type="button"
                            class="icon-btn"
                            aria-label={`Rename ${entry.name}`}
                            title="Rename or move"
                            onClick={() => openRename(entry)}
                          >
                            <Icon name="edit" />
                          </button>
                          <Show when={entry.type !== "symlink"}>
                            <button
                              type="button"
                              class="icon-btn"
                              aria-label={`Delete ${entry.name}`}
                              title="Delete"
                              onClick={() => openDelete(entry)}
                            >
                              <Icon name="trash" />
                            </button>
                          </Show>
                        </div>
                      </li>
                    );
                  }}
                </For>
              </ul>
            </Show>
          </div>
        </section>
      </Show>

      <Show when={createKind()}>
        {(kind) => (
          <Modal
            open={true}
            onOpenChange={(open) => {
              if (!open && !createBusy()) setCreateKind(null);
            }}
            title={kind() === "file" ? "New file" : "New directory"}
            description="The path is relative to the current directory. Nested paths are passed to the server."
          >
            <form class="space-y-3" onSubmit={submitCreate}>
              <div class="field">
                <label class="label" for="create-name">
                  {kind() === "file" ? "File path" : "Directory path"}
                </label>
                <input
                  id="create-name"
                  class="input"
                  type="text"
                  autocomplete="off"
                  autofocus
                  value={createName()}
                  onInput={(event) => setCreateName(event.currentTarget.value)}
                  placeholder={kind() === "file" ? "notes.md" : "assets"}
                />
                <div class="hint">
                  Creates: <span class="mono break-all">{createTarget()}</span>
                </div>
              </div>
              <Show when={createError()}>
                <div class="alert alert-danger break-words" role="alert">
                  {createError()}
                </div>
              </Show>
              <div class="flex justify-end gap-2">
                <button
                  type="button"
                  class="btn"
                  onClick={() => setCreateKind(null)}
                  disabled={createBusy()}
                >
                  Cancel
                </button>
                <button type="submit" class="btn btn-primary" disabled={createBusy()}>
                  <Show when={createBusy()}>
                    <span class="spinner" aria-hidden="true" />
                  </Show>
                  {createBusy() ? "Creating…" : "Create"}
                </button>
              </div>
            </form>
          </Modal>
        )}
      </Show>

      <Show when={renameEntry()}>
        {(entry) => (
          <Modal
            open={true}
            onOpenChange={(open) => {
              if (!open && !renameBusy()) setRenameEntry(null);
            }}
            title={`Rename ${entry().type === "directory" ? "directory" : entry().type === "symlink" ? "alias" : "file"}`}
            description="Enter the full new path relative to the uploads root."
          >
            <form class="space-y-3" onSubmit={submitRename}>
              <div class="field">
                <label class="label" for="rename-path">
                  New path
                </label>
                <input
                  id="rename-path"
                  class="input mono"
                  type="text"
                  autocomplete="off"
                  autofocus
                  value={renameValue()}
                  onInput={(event) => setRenameValue(event.currentTarget.value)}
                />
              </div>
              <Show when={renameError()}>
                <div class="alert alert-danger break-words" role="alert">
                  {renameError()}
                </div>
              </Show>
              <div class="flex justify-end gap-2">
                <button
                  type="button"
                  class="btn"
                  onClick={() => setRenameEntry(null)}
                  disabled={renameBusy()}
                >
                  Cancel
                </button>
                <button type="submit" class="btn btn-primary" disabled={renameBusy()}>
                  <Show when={renameBusy()}>
                    <span class="spinner" aria-hidden="true" />
                  </Show>
                  {renameBusy() ? "Renaming…" : "Rename"}
                </button>
              </div>
            </form>
          </Modal>
        )}
      </Show>

      <Show when={deleteEntry()}>
        {(entry) => (
          <Modal
            open={true}
            onOpenChange={(open) => {
              if (!open && !deleteBusy()) setDeleteEntry(null);
            }}
            title={entry().type === "symlink" ? "Delete alias?" : "Delete item?"}
            description={
              entry().type === "symlink"
                ? "Only the symlink is removed. The target is not deleted."
                : entry().type === "directory"
                  ? "Directories with contents require recursive deletion."
                  : "This action cannot be undone."
            }
          >
            <div class="space-y-3">
              <div class="panel-muted p-3 font-mono text-xs break-all">{entry().path}</div>
              <Show when={entry().type === "symlink"}>
                <p class="hint">
                  Alias target:{" "}
                  <span class="mono break-all">{entry().symlinkTarget || "unknown"}</span>. Removing
                  the alias leaves the target untouched.
                </p>
              </Show>
              <Show when={entry().type === "directory"}>
                <label class="flex items-start gap-2 text-sm">
                  <input
                    type="checkbox"
                    class="mt-0.5"
                    checked={deleteRecursive()}
                    onChange={(event) => setDeleteRecursive(event.currentTarget.checked)}
                    disabled={deleteBusy()}
                  />
                  <span>
                    <strong>Delete recursively</strong>
                    <span class="hint block">
                      Delete all files and directories inside this folder. Required for non-empty
                      directories.
                    </span>
                  </span>
                </label>
              </Show>
              <Show when={deleteError()}>
                <div class="alert alert-danger break-words" role="alert">
                  {deleteError()}
                </div>
              </Show>
              <div class="flex flex-wrap justify-end gap-2">
                <button
                  type="button"
                  class="btn"
                  onClick={() => setDeleteEntry(null)}
                  disabled={deleteBusy()}
                >
                  Cancel
                </button>
                <button
                  type="button"
                  class="btn btn-danger"
                  onClick={() => void confirmDelete()}
                  disabled={deleteBusy()}
                >
                  <Show when={deleteBusy()}>
                    <span class="spinner" aria-hidden="true" />
                  </Show>
                  {deleteBusy()
                    ? "Deleting…"
                    : entry().type === "symlink"
                      ? "Delete alias"
                      : "Delete"}
                </button>
              </div>
            </div>
          </Modal>
        )}
      </Show>

      <Show when={aliasOpen()}>
        <Modal
          open={true}
          onOpenChange={(open) => {
            if (!open && !aliasBusy()) setAliasOpen(false);
          }}
          title="Create alias (symlink)"
          description="The alias points to a target inside uploads. The server stores a relative symlink target computed from the alias folder."
          wide
        >
          <form class="space-y-4" onSubmit={submitAlias}>
            <div class="grid gap-3 sm:grid-cols-2">
              <div class="field">
                <label class="label" for="alias-path">
                  Alias path (relative to uploads root)
                </label>
                <input
                  id="alias-path"
                  class="input mono"
                  type="text"
                  autocomplete="off"
                  autofocus
                  value={aliasPath()}
                  onInput={(event) => setAliasPath(event.currentTarget.value)}
                  placeholder="alias-name.html"
                />
                <div class="hint">Example: pages/my-alias.html</div>
              </div>
              <div class="field">
                <label class="label" for="alias-target">
                  Target path (relative to uploads root)
                </label>
                <input
                  id="alias-target"
                  class="input mono"
                  type="text"
                  autocomplete="off"
                  value={aliasTarget()}
                  onInput={(event) => setAliasTarget(event.currentTarget.value)}
                  placeholder="posts/page.html"
                />
                <div class="hint">
                  Symlink target stored on disk (relative to alias folder):{" "}
                  <span class="mono break-all">{aliasServerTarget() || "—"}</span>
                </div>
              </div>
            </div>

            <div class="panel-muted space-y-2 p-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="text-sm font-semibold">
                  Choose a target in uploads
                  <span class="hint ml-2 font-normal">uploads/{aliasBrowsePath()}</span>
                </div>
                <div class="flex flex-wrap items-center gap-1">
                  <Show when={aliasBrowsePath()}>
                    <button
                      type="button"
                      class="btn btn-sm"
                      onClick={() => chooseAliasTarget(aliasBrowsePath())}
                    >
                      Choose current folder
                    </button>
                    <button
                      type="button"
                      class="btn btn-sm btn-ghost"
                      onClick={() => void loadAliasBrowse("")}
                    >
                      Root
                    </button>
                  </Show>
                  <button
                    type="button"
                    class="icon-btn h-7 w-7"
                    aria-label="Refresh target folder"
                    title="Refresh target folder"
                    onClick={() => void loadAliasBrowse(aliasBrowsePath())}
                  >
                    <Icon name="refresh" size={14} />
                  </button>
                </div>
              </div>
              <Show when={aliasBrowseLoading()}>
                <div class="flex items-center gap-2 p-2 text-xs text-[var(--owo-muted)]" role="status">
                  <span class="spinner" aria-hidden="true" />
                  Loading folders…
                </div>
              </Show>
              <Show when={!aliasBrowseLoading() && aliasBrowseError()}>
                <div class="alert alert-danger text-xs break-words" role="alert">
                  {aliasBrowseError()}
                </div>
              </Show>
              <Show when={!aliasBrowseLoading() && !aliasBrowseError()}>
                <div class="max-h-48 overflow-auto rounded-lg border border-[var(--owo-border)] bg-[var(--owo-surface)]">
                  <Show when={aliasBrowseEntries().length === 0}>
                    <div class="p-3 text-xs text-[var(--owo-muted)]">This folder is empty.</div>
                  </Show>
                  <For each={aliasBrowseEntries()}>
                    {(entry) => {
                      const blocked = entry.type === "symlink" && Boolean(entry.broken || entry.external);
                      return (
                        <div class="flex items-center gap-2 border-b border-[var(--owo-border)] px-2 py-1.5 text-xs last:border-b-0">
                          <Icon
                            name={entryIcon(entry)}
                            size={14}
                            class={
                              entry.type === "directory"
                                ? "shrink-0 text-[var(--owo-accent)]"
                                : "shrink-0 text-[var(--owo-muted)]"
                            }
                          />
                          <button
                            type="button"
                            class="min-w-0 flex-1 truncate text-left font-medium hover:underline disabled:opacity-60 disabled:no-underline"
                            onClick={() => {
                              if (entry.type === "directory") void loadAliasBrowse(entry.path);
                              else if (!blocked) chooseAliasTarget(entry.path);
                            }}
                            disabled={entry.type !== "directory" && blocked}
                          >
                            {entry.name}
                          </button>
                          <Show when={entry.broken}>
                            <span class="badge badge-danger">broken</span>
                          </Show>
                          <Show when={entry.external}>
                            <span class="badge badge-warn">external</span>
                          </Show>
                          <Show when={entry.type === "directory"}>
                            <button
                              type="button"
                              class="btn btn-sm"
                              onClick={() => void loadAliasBrowse(entry.path)}
                            >
                              Open
                            </button>
                            <button
                              type="button"
                              class="btn btn-sm"
                              onClick={() => chooseAliasTarget(entry.path)}
                            >
                              Choose
                            </button>
                          </Show>
                          <Show when={entry.type !== "directory"}>
                            <button
                              type="button"
                              class="btn btn-sm"
                              disabled={blocked}
                              onClick={() => chooseAliasTarget(entry.path)}
                            >
                              Choose
                            </button>
                          </Show>
                        </div>
                      );
                    }}
                  </For>
                </div>
              </Show>
            </div>

            <Show when={aliasError()}>
              <div class="alert alert-danger break-words" role="alert">
                {aliasError()}
              </div>
            </Show>
            <div class="flex flex-wrap justify-end gap-2">
              <button
                type="button"
                class="btn"
                onClick={() => setAliasOpen(false)}
                disabled={aliasBusy()}
              >
                Cancel
              </button>
              <button type="submit" class="btn btn-primary" disabled={aliasBusy()}>
                <Show when={aliasBusy()}>
                  <span class="spinner" aria-hidden="true" />
                </Show>
                {aliasBusy() ? "Creating…" : "Create alias"}
              </button>
            </div>
          </form>
        </Modal>
      </Show>

      <Show when={overwriteRequest()}>
        {(request) => (
          <Modal
            open={true}
            onOpenChange={(open) => {
              if (!open) cancelOverwrite();
            }}
            title="Overwrite existing file?"
            description="The upload endpoint reported that this path already exists."
          >
            <div class="space-y-3">
              <p class="text-sm">
                A file already exists at{" "}
                <span class="mono break-all text-[var(--owo-text)]">{request().path}</span>.
                Overwriting replaces its contents and cannot be undone.
              </p>
              <div class="flex flex-wrap justify-end gap-2">
                <button type="button" class="btn" onClick={cancelOverwrite}>
                  Cancel
                </button>
                <button type="button" class="btn btn-danger" onClick={confirmOverwrite}>
                  Overwrite
                </button>
              </div>
            </div>
          </Modal>
        )}
      </Show>
    </div>
  );
}
