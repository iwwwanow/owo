import {
  ErrorBoundary,
  Match,
  Show,
  Switch,
  createEffect,
  createSignal,
  onMount,
} from "solid-js";
import { adminApi, describeError } from "./api";
import type { FeatureState, Health } from "./types";
import { Icon } from "./components/Icon";
import { ToastRegion } from "./components/Toast";
import { Files } from "./features/Files";
import { Extensions } from "./features/Extensions";
import { StatusView } from "./features/Status";

type AppView = "files" | "extensions" | "status";
type Theme = "light" | "dark";

function readStoredTheme(): Theme | null {
  try {
    const value = localStorage.getItem("owo-admin-theme");
    return value === "light" || value === "dark" ? value : null;
  } catch {
    return null;
  }
}

function FeatureIndicator(props: { label: string; feature?: FeatureState; loading: boolean }) {
  const active = () => props.feature?.active === true;
  const state = () =>
    props.loading ? "checking" : props.feature?.state || (active() ? "active" : "inactive");
  const reason = () => props.feature?.reason || (props.loading ? "Checking feature availability…" : "");

  return (
    <span
      class={active() ? "badge badge-ok" : props.loading ? "badge" : "badge badge-warn"}
      title={reason()}
      aria-label={`${props.label}: ${state()}${reason() ? ` — ${reason()}` : ""}`}
      role="status"
    >
      <span class="status-dot" aria-hidden="true" />
      <span>{props.label}</span>
      <span class="opacity-80">{state()}</span>
    </span>
  );
}

function Unavailable(props: {
  featureName: string;
  feature?: FeatureState;
  detail: string;
  onStatus: () => void;
}) {
  return (
    <section class="panel mx-auto max-w-2xl space-y-3 p-6 text-center" aria-label="Section unavailable">
      <div class="badge badge-warn mx-auto">
        <Icon name="alert" size={12} />
        feature inactive
      </div>
      <h2 class="text-lg font-bold">{props.featureName} is not available</h2>
      <p class="text-sm text-[var(--owo-muted)]">
        {props.feature?.reason || "The required service feature is inactive."}
      </p>
      <p class="hint">{props.detail}</p>
      <button type="button" class="btn btn-sm" onClick={() => props.onStatus()}>
        <Icon name="info" />
        View status
      </button>
    </section>
  );
}

export default function App() {
  const [health, setHealth] = createSignal<Health | null>(null);
  const [healthError, setHealthError] = createSignal<string | null>(null);
  const [healthLoading, setHealthLoading] = createSignal(true);
  const [view, setView] = createSignal<AppView>("files");

  const storedTheme = readStoredTheme();
  const prefersDark =
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches;
  const [theme, setTheme] = createSignal<Theme>(storedTheme ?? (prefersDark ? "dark" : "light"));

  let healthSeq = 0;

  const panelFeature = () => health()?.features?.["admin.panel"];
  const extensionsFeature = () => health()?.features?.["admin.extensions"];
  const panelActive = () => panelFeature()?.active === true;
  const extensionsActive = () => extensionsFeature()?.active === true;

  createEffect(() => {
    const current = theme();
    const root = document.documentElement;
    root.classList.toggle("dark", current === "dark");
    root.classList.toggle("light", current === "light");
    try {
      localStorage.setItem("owo-admin-theme", current);
    } catch {
      // Storage can be unavailable; the theme still applies for this tab.
    }
  });

  async function loadHealth(initial: boolean) {
    const seq = ++healthSeq;
    setHealthLoading(true);
    setHealthError(null);
    try {
      const result = await adminApi.health();
      if (seq !== healthSeq) return;
      setHealth(result);
      const panel = result.features?.["admin.panel"]?.active === true;
      const extensions = result.features?.["admin.extensions"]?.active === true;
      if (initial) {
        setView(panel ? "files" : extensions ? "extensions" : "status");
      } else {
        if (view() === "files" && !panel) setView(extensions ? "extensions" : "status");
        if (view() === "extensions" && !extensions) setView(panel ? "files" : "status");
      }
    } catch (err) {
      if (seq !== healthSeq) return;
      setHealthError(describeError(err));
    } finally {
      if (seq === healthSeq) setHealthLoading(false);
    }
  }

  onMount(() => {
    void loadHealth(true);
  });

  function toggleTheme() {
    setTheme((current) => (current === "dark" ? "light" : "dark"));
  }

  return (
    <div class="flex min-h-screen flex-col">
      <header class="sticky top-0 z-40 border-b border-[var(--owo-border)] bg-[var(--owo-surface)] backdrop-blur">
        <div class="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2 sm:px-5">
          <div class="flex items-center gap-2">
            <span class="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--owo-accent)] text-lg font-black text-[var(--owo-accent-fg)]">
              o
            </span>
            <div class="leading-tight">
              <div class="text-sm font-bold">owo admin</div>
              <div class="hint hidden sm:block">Files, previews and extensions</div>
            </div>
          </div>

          <nav aria-label="Main navigation" class="flex flex-wrap items-center gap-1 sm:ml-3">
            <button
              type="button"
              class="btn btn-ghost btn-sm"
              classList={{
                "bg-[var(--owo-accent-soft)] text-[var(--owo-accent)]": view() === "files",
              }}
              aria-current={view() === "files" ? "page" : undefined}
              disabled={!panelActive()}
              title={
                panelActive()
                  ? "Browse and edit files"
                  : panelFeature()?.reason || (healthLoading() ? "Checking features…" : "admin.panel is inactive")
              }
              onClick={() => setView("files")}
            >
              <Icon name="folder" />
              Files
            </button>
            <Show when={extensionsActive()}>
              <button
                type="button"
                class="btn btn-ghost btn-sm"
                classList={{
                  "bg-[var(--owo-accent-soft)] text-[var(--owo-accent)]": view() === "extensions",
                }}
                aria-current={view() === "extensions" ? "page" : undefined}
                title="Manage extensions"
                onClick={() => setView("extensions")}
              >
                <Icon name="puzzle" />
                Extensions
              </button>
            </Show>
            <button
              type="button"
              class="btn btn-ghost btn-sm"
              classList={{
                "bg-[var(--owo-accent-soft)] text-[var(--owo-accent)]": view() === "status",
              }}
              aria-current={view() === "status" ? "page" : undefined}
              title="Service and feature status"
              onClick={() => setView("status")}
            >
              <Icon name="info" />
              Status
            </button>
          </nav>

          <div class="ml-auto flex items-center gap-2">
            <div class="hidden flex-wrap items-center justify-end gap-1.5 md:flex">
              <FeatureIndicator
                label="admin.panel"
                feature={panelFeature()}
                loading={healthLoading() && health() === null}
              />
              <FeatureIndicator
                label="admin.extensions"
                feature={extensionsFeature()}
                loading={healthLoading() && health() === null}
              />
            </div>
            <button
              type="button"
              class="icon-btn"
              onClick={toggleTheme}
              aria-label={theme() === "dark" ? "Switch to light theme" : "Switch to dark theme"}
              title={theme() === "dark" ? "Switch to light theme" : "Switch to dark theme"}
            >
              <Icon name={theme() === "dark" ? "sun" : "moon"} />
            </button>
          </div>

          <div class="flex w-full flex-wrap items-center gap-1.5 md:hidden">
            <FeatureIndicator
              label="admin.panel"
              feature={panelFeature()}
              loading={healthLoading() && health() === null}
            />
            <FeatureIndicator
              label="admin.extensions"
              feature={extensionsFeature()}
              loading={healthLoading() && health() === null}
            />
          </div>
        </div>
      </header>

      <main class="mx-auto w-full max-w-7xl flex-1 p-3 sm:p-5">
        <Show
          when={health() !== null}
          fallback={
            <div class="panel mx-auto max-w-2xl space-y-3 p-6">
              <Show
                when={healthError()}
                fallback={
                  <div class="flex items-center gap-2 text-[var(--owo-muted)]" role="status">
                    <span class="spinner" aria-hidden="true" />
                    Checking admin API status…
                  </div>
                }
              >
                <div class="alert alert-danger break-words" role="alert">
                  <strong>Could not reach the admin API.</strong> {healthError()}
                </div>
                <button type="button" class="btn btn-sm" onClick={() => void loadHealth(true)}>
                  <Icon name="refresh" />
                  Retry
                </button>
              </Show>
            </div>
          }
        >
          <Show when={healthError()}>
            <div class="alert alert-warn mb-3 flex flex-wrap items-center gap-2" role="status">
              <Icon name="alert" />
              <span class="min-w-0 flex-1 break-words">
                Could not refresh status: {healthError()}
              </span>
              <button type="button" class="btn btn-sm" onClick={() => void loadHealth(false)}>
                Retry
              </button>
            </div>
          </Show>

          <ErrorBoundary
            fallback={(error, reset) => (
              <div class="panel space-y-3 p-4" role="alert">
                <div class="alert alert-danger break-words">
                  <strong>Something went wrong in this view.</strong> {describeError(error)}
                </div>
                <button type="button" class="btn btn-sm" onClick={() => reset()}>
                  <Icon name="refresh" />
                  Try again
                </button>
              </div>
            )}
          >
            <Switch>
              <Match when={view() === "files"}>
                <Show
                  when={panelActive()}
                  fallback={
                    <Unavailable
                      featureName="admin.panel"
                      feature={panelFeature()}
                      detail="Files and Preview require the admin.panel feature to be active."
                      onStatus={() => setView("status")}
                    />
                  }
                >
                  <Files />
                </Show>
              </Match>
              <Match when={view() === "extensions"}>
                <Show
                  when={extensionsActive()}
                  fallback={
                    <Unavailable
                      featureName="admin.extensions"
                      feature={extensionsFeature()}
                      detail="The Extensions section requires admin.extensions and a configured ADMIN_TOKEN."
                      onStatus={() => setView("status")}
                    />
                  }
                >
                  <Extensions />
                </Show>
              </Match>
              <Match when={view() === "status"}>
                <StatusView
                  health={health()}
                  loading={healthLoading()}
                  error={healthError()}
                  onRefresh={() => void loadHealth(false)}
                />
              </Match>
            </Switch>
          </ErrorBoundary>
        </Show>
      </main>

      <ToastRegion />
    </div>
  );
}
