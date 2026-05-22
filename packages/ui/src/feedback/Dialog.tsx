import { Button, Modal, Text } from "@flodesk/grain";
import type { ReactNode } from "react";

interface ConfirmDialogProps {
  isOpen: boolean;
  title: string;
  body: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  isDestructive?: boolean;
  isWorking?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

export const ConfirmDialog = ({
  isOpen,
  title,
  body,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  isDestructive,
  isWorking,
  onConfirm,
  onClose,
}: ConfirmDialogProps) => (
  <Modal
    isOpen={isOpen}
    onClose={onClose}
    hasCloseButton
    cardMaxWidth="narrow"
    title={title}
    disableCloseHandler={isWorking}
  >
    <Text tag="div" size="m" color="content2">
      {body}
    </Text>
    <div className="fd-dialog-actions">
      <Button variant="neutral" size="m" onClick={onClose}>
        {cancelLabel}
      </Button>
      <Button
        variant={isDestructive ? "danger" : "accent"}
        size="m"
        onClick={onConfirm}
        isDisabled={isWorking}
        hasSpinner={isWorking}
      >
        {confirmLabel}
      </Button>
    </div>
  </Modal>
);

export const DestructiveActionDialog = (
  props: Omit<ConfirmDialogProps, "isDestructive">,
) => <ConfirmDialog {...props} isDestructive />;
