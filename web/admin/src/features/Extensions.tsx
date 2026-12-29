import { For, Show, createSignal, onMount } from "solid-js";
import { adminApi, describeError, errorStatus } from "../api";
import type {
  CatalogEntry,
  ExtensionSourceKind,
  ExtensionStatus,
} from "../types";
import { basename, normalizeRel } from "../lib/path";
import { Modal } from "../components/Modal";
import { Icon } from "../components/Icon";
import { pushToast } from "../components/Toast";

type CatalogSource = "native" | "community";

function ownerParams(params: ExtensionStatus["params"]): Record<string, unknown> {
  if (Array.isArray(params)) {
    const out: Record<string, unknown> = {};
    for (const param of params) {
      if (param.hasValue) out[param.name] = param.value;
    }
    return out;
  }
  return params ?? {};
}

function scopeLabel(scope: ExtensionStatus["scope"]): string {
  if (!scope) return "";
  if (typeof scope === "string") return scope;
  return scope.children ? "self + children" : "self";
}

function revisionLabel(revision: ExtensionStatus["revision"]): string {
  if (revision === undefined) return "";
  if (typeof revision === "number") return String(revision);
  return [revision.sourceKind, revision.pin].filter((part) => part).join(" ");
}

export function Extensions() {
  const [items, setItems] = createSignal<ExtensionStatus[]>([]);
  const [selectedPath, setSelectedPath] = createSignal<string | null>(null);
  const [loadingList, setLoadingList] = createSignal(true);
  const [listError, setListError] = createSignal<string | null>(null);
  const [listErrorStatus, setListErrorStatus] = createSignal<number | null>(null);

  const [detailLoading, setDetailLoading] = createSignal(false);
  const [detailError, setDetailError] = createSignal<string | null>(null);
  const [toggleBusy, setToggleBusy] = createSignal<"enabled" | "trusted" | null>(null);

  const [draftPath, setDraftPath] = createSignal<string | null>(null);
  const [allowDraft, setAllowDraft] = createSignal("");
  const [paramsDraft, setParamsDraft] = createSignal("{}");
  const [allowError, setAllowError] = createSignal<string | null>(null);
  const [paramsError, setParamsError] = createSignal<string | null>(null);
  const [savingAllow, setSavingAllow] = createSignal(false);
  const [savingParams, setSavingParams] = createSignal(false);

  const [actionMode, setActionMode] = createSignal<"install" | "update" | null>(null);
  const [formPath, setFormPath] = createSignal("");
  const [formSource, setFormSource] = createSignal<ExtensionSourceKind>("local");
  const [formLocation, setFormLocation] = createSignal("");
  const [formPin, setFormPin] = createSignal("");
  const [formError, setFormError] = createSignal<string | null>(null);
  const [formBusy, setFormBusy] = createSignal(false);

  const [catalogSource, setCatalogSource] = createSignal<CatalogSource>("native");
  const [catalogPin, setCatalogPin] = createSignal("");
  const [catalogItems, setCatalogItems] = createSignal<CatalogEntry[]>([]);
  const [catalogLoading, setCatalogLoading] = createSignal(false);
  const [catalogLoaded, setCatalogLoaded] = createSignal(false);
  const [catalogError, setCatalogError] = createSignal<string | null>(null);
  const [catalogErrorStatus, setCatalogErrorStatus] = createSignal<number | null>(null);
  const [installingPath, setInstallingPath] = createSignal<string | null>(null);

  const selected = () => {
    const path = selectedPath();
    if (!path) return null;
    return items().find((item) => item.path === path) ?? null;
  };

  function upsertItem(status: ExtensionStatus) {
    setItems((current) => {
      const index = current.findIndex((item) => item.path === status.path);
      if (index === -1) return [...current, status];
      const copy = [...current];
      copy[index] = { ...copy[index], ...status };
      return copy;
    });
  }

  function syncDrafts(status: ExtensionStatus | null) {
    setDraftPath(status?.path ?? null);
    setAllowDraft((status?.httpAllowlist ?? []).join("\n"));
    setParamsDraft(JSON.stringify(ownerParams(status?.params), null, 2));
    setAllowError(null);
    setParamsError(null);
  }

  async function refreshSelected() {
    const path = selectedPath();
    if (!path) return;
    setDetailLoading(true);
    setDetailError(null);
    try {
      const status = await adminApi.getExtension(path);
      if (selectedPath() !== path) return;
      upsertItem(status);
      syncDrafts(status);
    } catch (err) {
      if (selectedPath() !== path) return;
      setDetailError(describeError(err));
    } finally {
      if (selectedPath() === path) setDetailLoading(false);
    }
  }

  async function selectExtension(path: string) {
    const changed = selectedPath() !== path;
    setSelectedPath(path);
    setDetailError(null);
    if (changed) setDraftPath(null);
    await refreshSelected();
  }

  async function loadList() {
    setLoadingList(true);
    setListError(null);
    setListErrorStatus(null);
    try {
      const data = await adminApi.listExtensions();
      const list = Array.isArray(data) ? data : [];
      setItems(list);
      const current = selectedPath();
      if (current && !list.some((item) => item.path === current)) {
        setSelectedPath(null);
        syncDrafts(null);
        setDetailError(null);
      } else if (!current && list.length > 0) {
        await selectExtension(list[0].path);
      }
    } catch (err) {
      setListError(describeError(err));
      setListErrorStatus(errorStatus(err));
    } finally {
      setLoadingList(false);
    }
  }

  async function refreshAll() {
    await loadList();
    if (selectedPath()) await refreshSelected();
  }

  async function toggleField(field: "enabled" | "trusted", value: boolean) {
    const current = selected();
    if (!current) return;
    setToggleBusy(field);
    setDetailError(null);
    try {
      const status = await adminApi.patchExtension(
        current.path,
        field === "enabled" ? { enabled: value } : { trusted: value },
      );
      upsertItem(status);
      pushToast(
        "success",
        `${field === "enabled" ? "Enabled" : "Trusted"} ${value ? "on" : "off"} for ${status.path || current.path}`,
      );
    } catch (err) {
      const message = describeError(err);
      setDetailError(message);
      pushToast("error", `Could not update ${field}: ${message}`);
    } finally {
      setToggleBusy(null);
    }
  }

  async function saveAllowlist() {
    const current = selected();
    if (!current || savingAllow()) return;
    const allowlist = Array.from(
      new Set(
        allowDraft()
          .split(/\r?\n/)
          .map((line) => line.trim())
          .filter((line) => line.length > 0),
      ),
    );
    setSavingAllow(true);
    setAllowError(null);
    try {
      const status = await adminApi.patchExtension(current.path, { allowlist });
      upsertItem(status);
      setAllowDraft((status.httpAllowlist ?? allowlist).join("\n"));
      pushToast("success", `Updated HTTP allowlist for ${status.path || current.path}`);
    } catch (err) {
      const message = describeError(err);
      setAllowError(message);
      pushToast("error", `Could not update HTTP allowlist: ${message}`);
    } finally {
      setSavingAllow(false);
    }
  }

  async function saveParams() {
    const current = selected();
    if (!current || savingParams()) return;
    const raw = paramsDraft().trim();
    let parsed: unknown;
    try {
      parsed = raw ? JSON.parse(raw) : {};
    } catch (err) {
      setParamsError(`Invalid JSON: ${err instanceof Error ? err.message : "parse error"}`);
      return;
    }
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      setParamsError("Params must be a JSON object.");
      return;
    }
    setSavingParams(true);
    setParamsError(null);
    try {
      const status = await adminApi.patchExtension(current.path, {
        params: parsed as Record<string, unknown>,
      });
      upsertItem(status);
      setParamsDraft(JSON.stringify(ownerParams(status.params ?? parsed), null, 2));
      pushToast("success", `Updated params for ${status.path || current.path}`);
    } catch (err) {
      const message = describeError(err);
      setParamsError(message);
      pushToast("error", `Could not update params: ${message}`);
    } finally {
      setSavingParams(false);
    }
  }

  function openInstall() {
    setFormPath("");
    setFormSource("local");
    setFormLocation("");
    setFormPin("");
    setFormError(null);
    setActionMode("install");
  }

  function openUpdate() {
    const current = selected();
    if (!current) return;
    setFormPath(current.path);
    const type = current.type;
    setFormSource(type === "native" || type === "community" || type === "local" ? type : "local");
    setFormLocation("");
    setFormPin("");
    setFormError(null);
    setActionMode("update");
  }

  async function submitAction(event: Event) {
    event.preventDefault();
    const mode = actionMode();
    if (!mode || formBusy()) return;
    const path = normalizeRel(formPath());
    if (!path) {
      setFormError("Path is required.");
      return;
    }
    const payload = {
      path,
      sourceKind: formSource(),
      location: formLocation().trim(),
      pin: formPin().trim(),
    };
    setFormBusy(true);
    setFormError(null);
    try {
      const status =
        mode === "install"
          ? await adminApi.installExtension(payload)
          : await adminApi.updateExtension(payload);
      upsertItem(status);
      const resultPath = (status && status.path) || path;
      setActionMode(null);
      pushToast("success", `${mode === "install" ? "Installed" : "Updated"} ${resultPath}`);
      await selectExtension(resultPath);
    } catch (err) {
      const message = describeError(err);
      setFormError(message);
      pushToast("error", `${mode === "install" ? "Install" : "Update"} failed: ${message}`);
    } finally {
      setFormBusy(false);
    }
  }

  async function loadCatalog() {
    if (catalogLoading()) return;
    setCatalogLoading(true);
    setCatalogError(null);
    setCatalogErrorStatus(null);
    setCatalogLoaded(false);
    try {
      const data = await adminApi.listCatalog(catalogSource(), catalogPin().trim());
      setCatalogItems(Array.isArray(data) ? data : []);
      setCatalogLoaded(true);
    } catch (err) {
      setCatalogItems([]);
      setCatalogError(describeError(err));
      setCatalogErrorStatus(errorStatus(err));
      setCatalogLoaded(true);
    } finally {
      setCatalogLoading(false);
    }
  }

  async function installFromCatalog(entry: CatalogEntry) {
    if (installingPath() || entry.error) return;
    setInstallingPath(entry.path);
    setCatalogError(null);
    setCatalogErrorStatus(null);
    try {
      const status = await adminApi.installExtension({
        path: entry.path,
        sourceKind: catalogSource(),
        location: "",
        pin: catalogPin().trim(),
      });
      upsertItem(status);
      const resultPath = (status && status.path) || entry.path;
      pushToast("success", `Installed ${resultPath} from catalog`);
      await selectExtension(resultPath);
    } catch (err) {
      const message = describeError(err);
      setCatalogError(message);
      setCatalogErrorStatus(errorStatus(err));
      pushToast("error", `Catalog install failed: ${message}`);
    } finally {
      setInstallingPath(null);
    }
  }

  onMount(() => {
    void loadList();
  });

  return (
    <div class="space-y-4">
      <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,21rem)_minmax(0,1fr)]">
        <aside class="panel overflow-hidden" aria-label="Installed extensions">
          <div class="flex flex-wrap items-center gap-2 border-b border-[var(--owo-border)] p-3">
            <div class="min-w-0 flex-1">
              <h2 class="text-sm font-bold">Installed extensions</h2>
              <div class="hint">{items().length} listed</div>
            </div>
            <button
              type="button"
              class="icon-btn"
              onClick={() => void refreshAll()}
              disabled={loadingList()}
              aria-label="Refresh extensions"
              title="Refresh extensions"
            >
              <Show when={loadingList()} fallback={<Icon name="refresh" />}>
                <span class="spinner" aria-hidden="true" />
              </Show>
            </button>
            <button type="button" class="btn btn-primary btn-sm" onClick={openInstall}>
              <Icon name="plus" />
              Install
            </button>
          </div>

          <Show when={loadingList() && items().length === 0}>
            <div class="flex items-center gap-2 p-4 text-[var(--owo-muted)]" role="status">
              <span class="spinner" aria-hidden="true" />
              Loading extensions…
            </div>
          </Show>

          <Show when={listError()}>
            <div class="space-y-2 p-3">
              <div class="alert alert-danger break-words" role="alert">
                <strong>Could not load extensions.</strong> {listError()}
              </div>
              <Show when={listErrorStatus() === 404 || listErrorStatus() === 503}>
                <p class="hint">
                  The extensions gateway (or ADMIN_TOKEN) may not be configured. Files and status
                  remain available.
                </p>
              </Show>
              <button type="button" class="btn btn-sm" onClick={() => void loadList()}>
                <Icon name="refresh" />
                Retry
              </button>
            </div>
          </Show>

          <Show when={!loadingList() && !listError() && items().length === 0}>
            <div class="p-5 text-center text-sm text-[var(--owo-muted)]">
              No extensions found.
            </div>
          </Show>

          <Show when={!listError() && items().length > 0}>
            <ul class="max-h-[60vh] overflow-auto p-1.5">
              <For each={items()}>
                {(extension) => (
                  <li>
                    <button
                      type="button"
                      class="w-full rounded-lg border border-transparent p-2.5 text-left hover:bg-[var(--owo-surface-2)]"
                      classList={{
                        "border-[var(--owo-accent)] bg-[var(--owo-accent-soft)]":
                          selectedPath() === extension.path,
                      }}
                      aria-current={selectedPath() === extension.path ? "true" : undefined}
                      onClick={() => void selectExtension(extension.path)}
                    >
                      <div class="flex items-center gap-2">
                        <Icon name="puzzle" class="shrink-0 text-[var(--owo-accent)]" />
                        <span class="min-w-0 flex-1 truncate font-semibold">
                          {extension.name || basename(extension.path)}
                        </span>
                        <Show when={extension.enabled}>
                          <span class="badge badge-ok">enabled</span>
                        </Show>
                      </div>
                      <div class="mono mt-1 truncate text-xs text-[var(--owo-muted)]" title={extension.path}>
                        {extension.path}
                      </div>
                      <div class="mt-1.5 flex flex-wrap items-center gap-1">
                        <Show when={extension.type}>
                          <span class="badge">{extension.type}</span>
                        </Show>
                        <Show when={extension.version}>
                          <span class="badge">v{extension.version}</span>
                        </Show>
                        <Show when={extension.trusted}>
                          <span class="badge badge-accent">trusted</span>
                        </Show>
                        <Show when={extension.error}>
                          <span class="badge badge-danger">error</span>
                        </Show>
                      </div>
                    </button>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </aside>

        <div class="min-w-0 space-y-4">
          <Show
            when={selected()}
            fallback={
              <div class="panel p-6 text-center text-sm text-[var(--owo-muted)]">
                Select an extension from the list to inspect and configure it.
              </div>
            }
          >
            {(extension) => (
              <section class="panel space-y-4 p-4" aria-label="Extension details">
                <div class="flex flex-wrap items-start gap-3">
                  <div class="min-w-0 flex-1">
                    <h2 class="break-all text-lg font-bold">
                      {extension().name || basename(extension().path)}
                    </h2>
                    <div class="mono mt-0.5 break-all text-xs text-[var(--owo-muted)]">
                      {extension().path}
                    </div>
                    <Show when={extension().description}>
                      <p class="mt-2 text-sm text-[var(--owo-muted)]">{extension().description}</p>
                    </Show>
                    <div class="mt-2 flex flex-wrap items-center gap-1.5">
                      <Show when={extension().enabled}>
                        <span class="badge badge-ok">enabled</span>
                      </Show>
                      <Show when={extension().trusted}>
                        <span class="badge badge-accent">trusted</span>
                      </Show>
                      <Show when={extension().type}>
                        <span class="badge">{extension().type}</span>
                      </Show>
                      <Show when={extension().version}>
                        <span class="badge">version {extension().version}</span>
                      </Show>
                      <Show when={extension().apiVersion !== undefined}>
                        <span class="badge">api {extension().apiVersion}</span>
                      </Show>
                      <Show when={scopeLabel(extension().scope)}>
                        <span class="badge">scope {scopeLabel(extension().scope)}</span>
                      </Show>
                      <Show when={revisionLabel(extension().revision)}>
                        <span class="badge">rev {revisionLabel(extension().revision)}</span>
                      </Show>
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      class="btn btn-sm"
                      onClick={() => void refreshSelected()}
                      disabled={detailLoading()}
                    >
                      <Show when={detailLoading()} fallback={<Icon name="refresh" />}>
                        <span class="spinner" aria-hidden="true" />
                      </Show>
                      Refresh
                    </button>
                    <button type="button" class="btn btn-sm" onClick={openUpdate}>
                      <Icon name="upload" />
                      Update
                    </button>
                  </div>
                </div>

                <Show when={extension().error}>
                  <div class="alert alert-danger break-words" role="alert">
                    <strong>Extension error:</strong> {extension().error}
                  </div>
                </Show>

                <Show when={detailError()}>
                  <div class="alert alert-danger break-words" role="alert">
                    <strong>Could not refresh details.</strong> {detailError()}
                  </div>
                </Show>

                <div class="grid gap-3 sm:grid-cols-2">
                  <div class="panel-muted p-3">
                    <div class="label">Permissions</div>
                    <div class="mt-1.5 flex flex-wrap gap-1">
                      <Show
                        when={(extension().permissions ?? []).length > 0}
                        fallback={<span class="hint">None listed</span>}
                      >
                        <For each={extension().permissions ?? []}>
                          {(permission) => <span class="badge">{permission}</span>}
                        </For>
                      </Show>
                    </div>
                  </div>
                  <div class="panel-muted p-3">
                    <div class="label">Events</div>
                    <div class="mt-1.5 flex flex-wrap gap-1">
                      <Show
                        when={(extension().events ?? []).length > 0}
                        fallback={<span class="hint">None listed</span>}
                      >
                        <For each={extension().events ?? []}>
                          {(event) => <span class="badge">{event}</span>}
                        </For>
                      </Show>
                    </div>
                  </div>
                </div>

                <div class="panel-muted flex flex-wrap gap-4 p-3">
                  <label class="flex items-start gap-2 text-sm">
                    <input
                      type="checkbox"
                      class="mt-0.5"
                      checked={extension().enabled === true}
                      disabled={toggleBusy() !== null || detailLoading()}
                      onChange={(event) => void toggleField("enabled", event.currentTarget.checked)}
                    />
                    <span>
                      <strong>Enabled</strong>
                      <span class="hint block">Allow the host to load and run this extension.</span>
                    </span>
                  </label>
                  <label class="flex items-start gap-2 text-sm">
                    <input
                      type="checkbox"
                      class="mt-0.5"
                      checked={extension().trusted === true}
                      disabled={toggleBusy() !== null || detailLoading()}
                      onChange={(event) => void toggleField("trusted", event.currentTarget.checked)}
                    />
                    <span>
                      <strong>Trusted</strong>
                      <span class="hint block">Grant trusted permissions defined by the manifest.</span>
                    </span>
                  </label>
                </div>

                <Show
                  when={draftPath() === extension().path}
                  fallback={
                    <div class="flex items-center gap-2 py-2 text-sm text-[var(--owo-muted)]" role="status">
                      <Show when={detailLoading()}>
                        <span class="spinner" aria-hidden="true" />
                      </Show>
                      {detailLoading()
                        ? "Loading extension configuration…"
                        : "Configuration is unavailable. Use Refresh to retry."}
                    </div>
                  }
                >
                  <div class="grid gap-4 xl:grid-cols-2">
                    <div class="space-y-2">
                      <div class="field">
                        <label class="label" for="extension-allowlist">
                          HTTP allowlist (one entry per line)
                        </label>
                        <textarea
                          id="extension-allowlist"
                          class="textarea"
                          rows={5}
                          spellcheck={false}
                          value={allowDraft()}
                          disabled={savingAllow()}
                          onInput={(event) => setAllowDraft(event.currentTarget.value)}
                          placeholder="api.example.com"
                        />
                        <div class="hint">Remove every line and save to clear the allowlist.</div>
                      </div>
                      <Show when={allowError()}>
                        <div class="alert alert-danger break-words" role="alert">
                          {allowError()}
                        </div>
                      </Show>
                      <div class="flex justify-end">
                        <button
                          type="button"
                          class="btn btn-primary btn-sm"
                          onClick={() => void saveAllowlist()}
                          disabled={savingAllow()}
                        >
                          <Show when={savingAllow()}>
                            <span class="spinner" aria-hidden="true" />
                          </Show>
                          {savingAllow() ? "Saving…" : "Save allowlist"}
                        </button>
                      </div>
                    </div>

                    <div class="space-y-2">
                      <div class="field">
                        <label class="label" for="extension-params">
                          Params (JSON object)
                        </label>
                        <textarea
                          id="extension-params"
                          class="textarea"
                          rows={8}
                          spellcheck={false}
                          value={paramsDraft()}
                          disabled={savingParams()}
                          onInput={(event) => setParamsDraft(event.currentTarget.value)}
                        />
                        <div class="hint">
                          Send a JSON object. Set a param to null to reset it to the manifest default.
                        </div>
                      </div>
                      <Show when={paramsError()}>
                        <div class="alert alert-danger break-words" role="alert">
                          {paramsError()}
                        </div>
                      </Show>
                      <div class="flex justify-end">
                        <button
                          type="button"
                          class="btn btn-primary btn-sm"
                          onClick={() => void saveParams()}
                          disabled={savingParams()}
                        >
                          <Show when={savingParams()}>
                            <span class="spinner" aria-hidden="true" />
                          </Show>
                          {savingParams() ? "Saving…" : "Save params"}
                        </button>
                      </div>
                    </div>
                  </div>
                </Show>
              </section>
            )}
          </Show>

          <section class="panel space-y-3 p-4" aria-label="Extension catalog">
            <div class="flex flex-wrap items-center gap-2">
              <div class="min-w-0 flex-1">
                <h2 class="text-sm font-bold">Extension catalog</h2>
                <div class="hint">Browse native or community entries by source and pin.</div>
              </div>
            </div>
            <div class="flex flex-wrap items-end gap-2">
              <div class="field min-w-[9rem]">
                <label class="label" for="catalog-source">
                  Source
                </label>
                <select
                  id="catalog-source"
                  class="select"
                  value={catalogSource()}
                  onChange={(event) => setCatalogSource(event.currentTarget.value as CatalogSource)}
                >
                  <option value="native">native</option>
                  <option value="community">community</option>
                </select>
              </div>
              <div class="field min-w-[12rem] flex-1">
                <label class="label" for="catalog-pin">
                  Pin (tag or commit)
                </label>
                <input
                  id="catalog-pin"
                  class="input mono"
                  type="text"
                  autocomplete="off"
                  value={catalogPin()}
                  onInput={(event) => setCatalogPin(event.currentTarget.value)}
                  placeholder="v1.0.0 or commit SHA"
                />
              </div>
              <button
                type="button"
                class="btn btn-primary"
                onClick={() => void loadCatalog()}
                disabled={catalogLoading()}
              >
                <Show when={catalogLoading()} fallback={<Icon name="refresh" />}>
                  <span class="spinner" aria-hidden="true" />
                </Show>
                {catalogLoading() ? "Loading…" : "Load catalog"}
              </button>
            </div>

            <Show when={catalogError()}>
              <div class="alert alert-danger space-y-1" role="alert">
                <div class="break-words">
                  <strong>Catalog request failed.</strong> {catalogError()}
                </div>
                <Show when={catalogErrorStatus() === 404 || catalogErrorStatus() === 503}>
                  <div class="text-xs">
                    The catalog service is unavailable or not configured. The rest of the extensions
                    UI still works.
                  </div>
                </Show>
              </div>
            </Show>

            <Show when={!catalogLoading() && !catalogError() && catalogItems().length > 0}>
              <ul class="divide-y divide-[var(--owo-border)] rounded-lg border border-[var(--owo-border)]">
                <For each={catalogItems()}>
                  {(entry) => (
                    <li class="flex flex-wrap items-start gap-2 p-3">
                      <div class="min-w-0 flex-1">
                        <div class="break-all font-semibold">
                          {entry.name || basename(entry.path)}
                        </div>
                        <div class="mono break-all text-xs text-[var(--owo-muted)]">
                          {entry.path}
                        </div>
                        <Show when={entry.description}>
                          <p class="mt-1 text-xs text-[var(--owo-muted)]">{entry.description}</p>
                        </Show>
                        <div class="mt-1.5 flex flex-wrap items-center gap-1">
                          <Show when={entry.type}>
                            <span class="badge">{entry.type}</span>
                          </Show>
                          <Show when={entry.version}>
                            <span class="badge">v{entry.version}</span>
                          </Show>
                          <Show when={entry.apiVersion !== undefined}>
                            <span class="badge">api {entry.apiVersion}</span>
                          </Show>
                        </div>
                        <Show when={entry.error}>
                          <div class="mt-1.5 break-words text-xs text-[var(--owo-danger)]">
                            {entry.error}
                          </div>
                        </Show>
                      </div>
                      <button
                        type="button"
                        class="btn btn-sm"
                        disabled={installingPath() !== null || Boolean(entry.error)}
                        onClick={() => void installFromCatalog(entry)}
                        title={entry.error ? "Fix the catalog entry error before installing" : `Install ${entry.path}`}
                      >
                        <Show
                          when={installingPath() === entry.path}
                          fallback={<Icon name="download" />}
                        >
                          <span class="spinner" aria-hidden="true" />
                        </Show>
                        {installingPath() === entry.path ? "Installing…" : `Install to ${entry.path}`}
                      </button>
                    </li>
                  )}
                </For>
              </ul>
            </Show>

            <Show
              when={
                !catalogLoading() &&
                !catalogError() &&
                catalogItems().length === 0 &&
                catalogLoaded()
              }
            >
              <div class="text-sm text-[var(--owo-muted)]">No catalog entries were returned.</div>
            </Show>
          </section>
        </div>
      </div>

      <Show when={actionMode()}>
        {(mode) => (
          <Modal
            open={true}
            onOpenChange={(open) => {
              if (!open && !formBusy()) setActionMode(null);
            }}
            title={mode() === "install" ? "Install extension" : "Update extension"}
            description="The server validates the manifest, source, pin and trust rules. Source kinds: local, native, community."
            wide
          >
            <form class="space-y-3" onSubmit={submitAction}>
              <div class="grid gap-3 sm:grid-cols-2">
                <div class="field sm:col-span-2">
                  <label class="label" for="action-path">
                    Extension path (relative to uploads root)
                  </label>
                  <input
                    id="action-path"
                    class="input mono"
                    type="text"
                    autocomplete="off"
                    autofocus
                    value={formPath()}
                    onInput={(event) => setFormPath(event.currentTarget.value)}
                    placeholder="my-extension"
                  />
                </div>
                <div class="field">
                  <label class="label" for="action-source">
                    Source kind
                  </label>
                  <select
                    id="action-source"
                    class="select"
                    value={formSource()}
                    onChange={(event) =>
                      setFormSource(event.currentTarget.value as ExtensionSourceKind)
                    }
                  >
                    <option value="local">local</option>
                    <option value="native">native</option>
                    <option value="community">community</option>
                  </select>
                </div>
                <div class="field">
                  <label class="label" for="action-pin">
                    Pin (tag or commit)
                  </label>
                  <input
                    id="action-pin"
                    class="input mono"
                    type="text"
                    autocomplete="off"
                    value={formPin()}
                    onInput={(event) => setFormPin(event.currentTarget.value)}
                    placeholder="v1.0.0 or commit SHA"
                  />
                </div>
                <div class="field sm:col-span-2">
                  <label class="label" for="action-location">
                    Location
                  </label>
                  <input
                    id="action-location"
                    class="input mono"
                    type="text"
                    autocomplete="off"
                    value={formLocation()}
                    onInput={(event) => setFormLocation(event.currentTarget.value)}
                    placeholder="Local archive/directory path, or catalog location"
                  />
                  <div class="hint">
                    Required or ignored depending on source kind; the server reports validation
                    errors as text.
                  </div>
                </div>
              </div>
              <Show when={formError()}>
                <div class="alert alert-danger break-words" role="alert">
                  {formError()}
                </div>
              </Show>
              <div class="flex justify-end gap-2">
                <button
                  type="button"
                  class="btn"
                  onClick={() => setActionMode(null)}
                  disabled={formBusy()}
                >
                  Cancel
                </button>
                <button type="submit" class="btn btn-primary" disabled={formBusy()}>
                  <Show when={formBusy()}>
                    <span class="spinner" aria-hidden="true" />
                  </Show>
                  {formBusy()
                    ? mode() === "install"
                      ? "Installing…"
                      : "Updating…"
                    : mode() === "install"
                      ? "Install"
                      : "Update"}
                </button>
              </div>
            </form>
          </Modal>
        )}
      </Show>
    </div>
  );
}
