import { For, createSignal } from "solid-js";
import { Icon } from "./Icon";

export type ToastKind = "success" | "error" | "info";

type ToastItem = {
  id: number;
  kind: ToastKind;
  message: string;
};

const [toasts, setToasts] = createSignal<ToastItem[]>([]);
let nextId = 0;

export function dismissToast(id: number) {
  setToasts((items) => items.filter((item) => item.id !== id));
}

export function pushToast(kind: ToastKind, message: string) {
  const id = ++nextId;
  setToasts((items) => [...items.slice(-4), { id, kind, message }]);
  const timeout = kind === "error" ? 9000 : 4500;
  window.setTimeout(() => dismissToast(id), timeout);
}

export function ToastRegion() {
  return (
    <div class="toast-region" aria-live="polite" aria-relevant="additions">
      <For each={toasts()}>
        {(toast) => (
          <div
            class={
              toast.kind === "success"
                ? "toast toast-ok"
                : toast.kind === "error"
                  ? "toast toast-error"
                  : "toast toast-info"
            }
            role={toast.kind === "error" ? "alert" : "status"}
            aria-atomic="true"
          >
            <Icon
              name={toast.kind === "success" ? "check" : toast.kind === "error" ? "alert" : "info"}
              class="mt-0.5 shrink-0"
              size={16}
            />
            <div class="min-w-0 flex-1 break-words">{toast.message}</div>
            <button
              type="button"
              class="icon-btn -mr-1 -mt-1 h-7 w-7 shrink-0"
              aria-label="Dismiss notification"
              onClick={() => dismissToast(toast.id)}
            >
              <Icon name="close" size={14} />
            </button>
          </div>
        )}
      </For>
    </div>
  );
}
