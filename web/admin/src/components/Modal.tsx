import { Show, type JSX } from "solid-js";
import { Dialog } from "@kobalte/core/dialog";
import { Button } from "@opencode/ui/button";
import { Icon } from "./Icon";

export function Modal(props: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  wide?: boolean;
  children: JSX.Element;
}) {
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay class="modal-overlay" />
        <Dialog.Content class={props.wide ? "modal-content modal-wide" : "modal-content"}>
          <div class="modal-header">
            <Dialog.Title class="modal-title">{props.title}</Dialog.Title>
            <Dialog.CloseButton class="icon-btn" aria-label="Close dialog">
              <Icon name="close" />
            </Dialog.CloseButton>
          </div>
          <div class="modal-body">
            <Show when={props.description}>
              <Dialog.Description class="hint mb-3">{props.description}</Dialog.Description>
            </Show>
            {props.children}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog>
  );
}

export function ConfirmDialog(props: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  confirmLabel: string;
  busy?: boolean;
  danger?: boolean;
  onConfirm: () => void;
  children?: JSX.Element;
}) {
  return (
    <Modal
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={props.title}
      description={props.description}
    >
      <div class="space-y-3">
        {props.children}
        <div class="flex flex-wrap justify-end gap-2 pt-1">
          <Button variant="outline" size="small" class="btn" onClick={() => props.onOpenChange(false)} disabled={props.busy}>
            Cancel
          </Button>
          <Button
            variant={props.danger ? "danger" : "submit"}
            size="small"
            class={props.danger ? "btn btn-danger" : "btn btn-primary"}
            onClick={() => props.onConfirm()}
            disabled={props.busy}
          >
            <Show when={props.busy}>
              <span class="spinner" aria-hidden="true" />
            </Show>
            {props.busy ? "Working…" : props.confirmLabel}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
