import { Trans, useLingui } from "@lingui/react/macro";
import { useState } from "react";
import { Dialog, Heading, Modal, ModalOverlay } from "react-aria-components";
import { useTvShellBack } from "@/tv/back";
import { exitApp } from "@/tv/exit";
import { isTv } from "@/tv/flag";
import { TvFocusGroup } from "@/tv/focus";
import { useTvDialog } from "@/tv/forms/dialog";
import { TvDialogButton } from "./TvDialogButton";

/** "Exit Kivo?" with No focused. No, or Back, returns focus to where it was. */
export function ExitDialog({ isOpen, onClose }: { isOpen: boolean; onClose: () => void }) {
  const { t } = useLingui();
  useTvDialog(isOpen, onClose);
  return (
    <ModalOverlay
      isOpen={isOpen}
      onOpenChange={(open) => !open && onClose()}
      isDismissable
      className="fixed inset-0 z-50 flex items-center justify-center bg-scrim"
    >
      <Modal className="w-full max-w-form rounded-lg bg-surface-raised p-10 shadow-overlay">
        <Dialog role="alertdialog" aria-label={t`Exit Kivo?`} data-part="tv-exit" className="outline-none">
          <Heading slot="title" className="text-xl font-semibold">
            <Trans>Exit Kivo?</Trans>
          </Heading>
          <TvFocusGroup focusKey="tv:exit" trap className="mt-10 flex justify-end gap-4">
            <TvDialogButton focusKey="tv:exit:no" onPress={onClose} autoFocus>
              <Trans>No</Trans>
            </TvDialogButton>
            <TvDialogButton focusKey="tv:exit:yes" onPress={exitApp}>
              <Trans>Exit</Trans>
            </TvDialogButton>
          </TvFocusGroup>
        </Dialog>
      </Modal>
    </ModalOverlay>
  );
}

/**
 * Back on a TV screen outside the signed-in shell, such as sign-in or setup,
 * when the screen doesn't handle it: it asks to exit, as Back at Home does.
 * Back must do something on the first screen, and the shell's own Back
 * isn't there to. Outside the TV build it renders nothing.
 */
export function TvExitOnBack() {
  return isTv ? <TvExitOnBackInner /> : null;
}

function TvExitOnBackInner() {
  const [exiting, setExiting] = useState(false);
  useTvShellBack(() => setExiting(true));
  return <ExitDialog isOpen={exiting} onClose={() => setExiting(false)} />;
}
