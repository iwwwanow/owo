import { Show, createSignal, on, onCleanup, onMount } from "solid-js";
import { adminApi, describeError } from "../api";
import { Icon } from "../components/Icon";

export function Preview(props: {
  path: string;
  onBack: () => void;
  onEdit?: (path: string) => void;
}) {
  const [url, setUrl] = createSignal<string | null>(null);
  const [loading, setLoading] = createSignal(true);
  const [error, setError] = createSignal<string | null>(null);
  const [frameLoaded, setFrameLoaded] = createSignal(false);
  const [frameFailed, setFrameFailed] = createSignal(false);
  const [refreshToken, setRefreshToken] = createSignal(0);

  let seq = 0;
  let frameTimer: number | undefined;

  function clearFrameTimer() {
    if (frameTimer !== undefined) {
      window.clearTimeout(frameTimer);
      frameTimer = undefined;
    }
  }

  function startFrameTimer(token: number) {
    clearFrameTimer();
    frameTimer = window.setTimeout(() => {
      if (token === seq && url() && !frameLoaded()) setFrameFailed(true);
    }, 12000);
  }

  async function loadPreview() {
    const token = ++seq;
    clearFrameTimer();
    setLoading(true);
    setError(null);
    setUrl(null);
    setFrameLoaded(false);
    setFrameFailed(false);
    setRefreshToken((value) => value + 1);
    try {
      const res = await adminApi.getPreview(props.path);
      if (token !== seq) return;
      if (!res || typeof res.url !== "string" || !res.url.trim()) {
        throw new Error("The server did not return a preview URL.");
      }
      setUrl(res.url.trim());
      startFrameTimer(token);
    } catch (err) {
      if (token !== seq) return;
      setError(describeError(err));
    } finally {
      if (token === seq) setLoading(false);
    }
  }

  function handleFrameLoad() {
    clearFrameTimer();
    setFrameLoaded(true);
    setFrameFailed(false);
  }

  function handleFrameError() {
    clearFrameTimer();
    setFrameLoaded(false);
    setFrameFailed(true);
  }

  onMount(() => {
    void loadPreview();
  });
  onCleanup(clearFrameTimer);

  createEffect(
    on(
      () => props.path,
      (current, previous) => {
        if (previous !== undefined && current !== previous) void loadPreview();
      },
      { defer: true },
    ),
  );

  return (
    <section class="space-y-3" aria-label="Page preview">
      <div class="panel overflow-hidden">
        <div class="flex flex-wrap items-center gap-2 border-b border-[var(--owo-border)] p-2">
          <button type="button" class="btn btn-ghost btn-sm" onClick={props.onBack}>
            <Icon name="arrow-left" />
            Back
          </button>
          <div class="min-w-0 flex-1 px-1">
            <div class="truncate font-semibold" title={props.path}>
              {props.path}
            </div>
            <div class="hint">Saved page on the public origin</div>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <Show when={props.onEdit && url() && !error()}>
              <button
                type="button"
                class="btn btn-sm"
                onClick={() => props.onEdit?.(props.path)}
              >
                <Icon name="edit" />
                Edit
              </button>
            </Show>
            <button
              type="button"
              class="btn btn-sm"
              onClick={() => void loadPreview()}
              disabled={loading()}
            >
              <Icon name="refresh" />
              Refresh
            </button>
            <Show when={url() && !error()}>
              <a
                class="btn btn-sm"
                href={url() ?? "#"}
                target="_blank"
                rel="noopener noreferrer"
              >
                <Icon name="external" />
                Open in new tab
              </a>
            </Show>
          </div>
        </div>

        <Show when={loading()}>
          <div class="flex items-center gap-2 p-6 text-[var(--owo-muted)]" role="status">
            <span class="spinner" aria-hidden="true" />
            Preparing preview…
          </div>
        </Show>

        <Show when={!loading() && error()}>
          <div class="space-y-3 p-4">
            <div class="alert alert-danger" role="alert">
              <strong>Preview URL unavailable.</strong>{" "}
              <span class="break-words">{error()}</span>
            </div>
            <p class="hint">
              You can retry, download the source file, or open it from the files list. The rest of the
              admin panel continues to work.
            </p>
            <div class="flex flex-wrap gap-2">
              <button type="button" class="btn btn-sm" onClick={() => void loadPreview()}>
                <Icon name="refresh" />
                Retry
              </button>
              <a class="btn btn-sm" href={adminApi.downloadUrl(props.path)} download>
                <Icon name="download" />
                Download file
              </a>
              <button type="button" class="btn btn-ghost btn-sm" onClick={props.onBack}>
                Back
              </button>
            </div>
          </div>
        </Show>

        <Show when={!loading() && !error() && url()}>
          <Show when={`${refreshToken()}|${url()}`} keyed>
            {(key) => {
              const src = key.slice(key.indexOf("|") + 1);
              return (
                <div class="relative">
                  <iframe
                    src={src}
                    title={`Preview of ${props.path}`}
                    class="h-[68vh] min-h-[360px] w-full border-0 bg-white"
                    referrerpolicy="no-referrer"
                    onLoad={handleFrameLoad}
                    onError={handleFrameError}
                  />
                  <Show when={!frameLoaded() && !frameFailed()}>
                    <div
                      class="pointer-events-none absolute inset-0 flex items-center justify-center bg-[var(--owo-surface)]"
                      role="status"
                    >
                      <div class="flex items-center gap-2 text-[var(--owo-muted)]">
                        <span class="spinner" aria-hidden="true" />
                        Loading page…
                      </div>
                    </div>
                  </Show>
                  <Show when={frameFailed()}>
                    <div class="absolute inset-x-0 bottom-0 p-3">
                      <div class="alert alert-warn flex flex-wrap items-center gap-2" role="alert">
                        <Icon name="alert" />
                        <span class="min-w-0 flex-1">
                          The preview page did not finish loading. It may be blocked by the preview
                          origin or by the frame policy.
                        </span>
                        <a
                          class="btn btn-sm"
                          href={url() ?? "#"}
                          target="_blank"
                          rel="noopener noreferrer"
                        >
                          <Icon name="external" />
                          Open preview in a new tab
                        </a>
                      </div>
                    </div>
                  </Show>
                </div>
              );
            }}
          </Show>
        </Show>
      </div>
    </section>
  );
}
