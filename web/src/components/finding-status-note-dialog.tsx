"use client";

import * as React from "react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldLabel } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { FINDING_STATUS_NOTE_MAX, normalizeStatusNote } from "@/lib/finding-status-note";

export interface FindingStatusNoteRequest {
  // How many findings the reason will apply to (more than one for the bulk menu).
  count?: number;
  // The reason to start from, when editing one that already exists.
  initial?: string;
  // "edit" changes the wording for a reason added or changed after the status was set.
  mode?: "mark" | "edit";
}

interface PendingRequest extends FindingStatusNoteRequest {
  resolve: (note: string | null) => void;
}

// Asks for the reason behind a status, as a promise: it resolves with the typed reason ("" when left empty) or with
// null when the person cancels, so the caller can drop the whole status change. Render `dialog` once next to the
// page's other content. Cancelling while another request is open closes the earlier one as cancelled.
export function useFindingStatusNotePrompt(): {
  ask: (request?: FindingStatusNoteRequest) => Promise<string | null>;
  dialog: React.ReactNode;
} {
  const [pending, setPending] = React.useState<PendingRequest | null>(null);
  const pendingRef = React.useRef<PendingRequest | null>(null);

  const settle = React.useCallback((note: string | null) => {
    const current = pendingRef.current;
    pendingRef.current = null;
    setPending(null);
    current?.resolve(note);
  }, []);

  const ask = React.useCallback(
    (request?: FindingStatusNoteRequest) =>
      new Promise<string | null>((resolve) => {
        pendingRef.current?.resolve(null);
        const next = { ...request, resolve };
        pendingRef.current = next;
        setPending(next);
      }),
    [],
  );

  const dialog = pending ? <FindingStatusNoteDialog request={pending} onSettle={settle} /> : null;
  return { ask, dialog };
}

function FindingStatusNoteDialog({
  request,
  onSettle,
}: {
  request: PendingRequest;
  onSettle: (note: string | null) => void;
}) {
  const [text, setText] = React.useState(request.initial ?? "");
  const count = request.count ?? 1;
  const editing = request.mode === "edit";
  const title = editing
    ? t("Edit reason")
    : count > 1
      ? t("Mark {count} findings as false positive", { count })
      : t("Mark as false positive");
  const confirm = editing ? t("Save") : t("Mark as false positive");

  return (
    <Dialog open onOpenChange={(open) => !open && onSettle(null)}>
      <DialogContent className="sm:max-w-lg">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            onSettle(normalizeStatusNote(text));
          }}
          className="grid gap-4"
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>
              {t(
                "Say why, for example what you checked that showed it is not real. The note is saved with the finding, and agents see it whenever they read the finding.",
              )}
            </DialogDescription>
          </DialogHeader>
          <Field>
            <FieldLabel htmlFor="finding-status-note">{t("Reason (optional)")}</FieldLabel>
            <Textarea
              id="finding-status-note"
              autoFocus
              rows={4}
              maxLength={FINDING_STATUS_NOTE_MAX}
              value={text}
              placeholder={t("The payload is not reflected; the response is the same generic error page")}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                // Enter alone adds a line; Ctrl/Cmd+Enter confirms.
                if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
                  e.preventDefault();
                  onSettle(normalizeStatusNote(text));
                }
              }}
            />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onSettle(null)}>
              {t("Cancel")}
            </Button>
            <Button type="submit">{confirm}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
