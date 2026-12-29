import { For, Show } from "solid-js";
import type { FeatureState, Health } from "../types";
import { Icon } from "../components/Icon";
import { Button } from "@opencode/ui/button";

export function StatusView(props: {
  health: Health | null;
  loading: boolean;
  error: string | null;
  onRefresh: () => void;
}) {
  const features = () => {
    const entries = Object.entries(props.health?.features ?? {});
    return entries.filter((entry): entry is [string, FeatureState] => entry[1] !== undefined);
  };

  return (
    <section class="space-y-4" aria-label="Admin status">
      <div class="panel space-y-4 p-4">
        <div class="flex flex-wrap items-start gap-2">
          <div class="min-w-0 flex-1">
            <h2 class="text-base font-bold">System status</h2>
            <p class="hint">
              Feature availability is reported by the admin panel service and controls which
              sections are available.
            </p>
          </div>
          <Button
            variant="outline"
            size="small"
            class="btn btn-sm"
            onClick={props.onRefresh}
            disabled={props.loading}
          >
            <Show when={props.loading} fallback={<Icon name="refresh" />}>
              <span class="spinner" aria-hidden="true" />
            </Show>
            {props.loading ? "Refreshing…" : "Refresh status"}
          </Button>
        </div>

        <Show when={props.error}>
          <div class="alert alert-danger break-words" role="alert">
            <strong>Status refresh failed.</strong> {props.error}
          </div>
        </Show>

        <Show when={props.health}>
          {(health) => (
            <div class="flex flex-wrap items-center gap-2">
              <span
                class={
                  health().status === "ok" ? "badge badge-ok" : "badge badge-warn"
                }
              >
                <span class="status-dot" aria-hidden="true" />
                overall status: {health().status}
              </span>
              <span class="hint">
                Feature checks come from <span class="mono">GET /api/health</span>.
              </span>
            </div>
          )}
        </Show>

        <div class="grid gap-3 sm:grid-cols-2">
          <For each={features()}>
            {([name, feature]) => (
              <article class="panel-muted space-y-2 p-3">
                <div class="flex flex-wrap items-center gap-2">
                  <h3 class="min-w-0 flex-1 break-all font-mono text-sm font-semibold">{name}</h3>
                  <span
                    class={feature.active ? "badge badge-ok" : "badge badge-warn"}
                  >
                    <span class="status-dot" aria-hidden="true" />
                    {feature.state || (feature.active ? "active" : "inactive")}
                  </span>
                </div>
                <div class="hint">
                  active: <strong class="text-[var(--owo-text)]">{feature.active ? "yes" : "no"}</strong>
                </div>
                <p class="break-words text-sm text-[var(--owo-muted)]">
                  {feature.reason || "No reason was provided."}
                </p>
                <Show when={name === "admin.panel"}>
                  <p class="hint">
                    Required for the Files and Preview sections. When inactive those sections are
                    disabled while the status page remains available.
                  </p>
                </Show>
                <Show when={name === "admin.extensions"}>
                  <p class="hint">
                    Required for the Extensions section. When inactive the Extensions navigation
                    entry is hidden.
                  </p>
                </Show>
              </article>
            )}
          </For>
        </div>

        <Show when={features().length === 0 && props.health}>
          <div class="hint">The health response did not include any feature entries.</div>
        </Show>
      </div>
    </section>
  );
}
