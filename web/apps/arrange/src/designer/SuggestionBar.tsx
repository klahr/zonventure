import { useT } from "../i18n.tsx";
import { peerColor, type Peer } from "../ui/presence.tsx";
import { Button } from "./dz/ui.tsx";

/**
 * Above the inspector while suggesting a change: the edits below are a
 * proposal, sent with an optional note for whoever has the step to accept.
 */
export function SuggestionBar({
  note,
  canSend,
  sending,
  onNote,
  onSend,
  onDiscard,
}: {
  note: string;
  /** Whether the proposal differs from the step yet. */
  canSend: boolean;
  sending: boolean;
  onNote: (note: string) => void;
  onSend: () => void;
  onDiscard: () => void;
}) {
  const t = useT();
  return (
    <div className="inspector__held suggest-bar" role="status">
      <span>
        <strong>{t.t("Suggesting a change.")}</strong> {t.t("Your edits here are a proposal: the step itself is not touched until it is accepted.")}
      </span>
      <input
        className="field__input"
        value={note}
        placeholder={t.t("Why? (optional)")}
        aria-label={t.t("Why?")}
        onChange={(e) => onNote(e.target.value)}
      />
      <span className="suggest-bar__actions">
        <Button size="sm" variant="primary" disabled={!canSend || sending} loading={sending} onClick={onSend}>
          {t.t("Send suggestion")}
        </Button>
        <Button size="sm" variant="ghost" onClick={onDiscard}>
          {t.t("Discard")}
        </Button>
      </span>
    </div>
  );
}

/**
 * Above the inspector when someone else has the step open: it shows
 * read-only until the author suggests a change or edits anyway.
 */
export function HeldBar({ holder, onSuggest, onTakeOver }: { holder: Peer; onSuggest: () => void; onTakeOver: () => void }) {
  const t = useT();
  return (
    <div className="inspector__held" role="status" style={{ "--peer": peerColor(holder) } as React.CSSProperties}>
      <span>{t.t("{{name}} is editing this step. Your changes would mix with theirs.", { name: holder.name.replace(/@.*/, "") })}</span>
      <Button size="sm" variant="primary" onClick={onSuggest}>
        {t.t("Suggest a change")}
      </Button>
      <Button size="sm" onClick={onTakeOver}>
        {t.t("Edit anyway")}
      </Button>
    </div>
  );
}
