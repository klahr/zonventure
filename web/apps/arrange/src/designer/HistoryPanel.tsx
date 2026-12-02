import { Rocket, Tag, X } from "lucide-react";
import type { adventures } from "@zonventure/api";
import { useT } from "../i18n.tsx";
import { Button, ICON, Notice } from "./dz/ui.tsx";
import type { Published } from "./useVersionHistory.ts";

/** Version history (dazyflow's .history-panel), in the right slot. */
export function HistoryPanel({
  versions,
  published,
  preview,
  publishing,
  onClose,
  onPreview,
  onLabel,
  onMakeLive,
}: {
  versions: adventures.GraphVersion[] | null;
  published: Published;
  preview: number | null;
  publishing: boolean;
  onClose: () => void;
  onPreview: (v: number) => void;
  onLabel: (v: adventures.GraphVersion) => void;
  onMakeLive: (v: adventures.GraphVersion) => void;
}) {
  const t = useT();
  const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: "medium", timeStyle: "short" });
  return (
    <div className="history-panel dz-history-in-slot">
      <div className="history-panel-head">
        <strong>{t.t("Version history")}</strong>
        <Button size="icon" onClick={onClose} aria-label={t.t("Dismiss")}>
          <X size={ICON.md} />
        </Button>
      </div>
      {versions === null ? (
        <Notice>{t.t("Loading…")}</Notice>
      ) : versions.length === 0 ? (
        <Notice>{t.t("No published versions yet.")}</Notice>
      ) : (
        <ul className="history-list">
          {versions.map((v, i) => (
            <li key={v.version}>
              <Button className={`history-row${preview === v.version ? " active" : ""}`} onClick={() => onPreview(v.version)} title={when(v.created_at)}>
                <span className="history-row-when">
                  {i === 0 ? t.t("Newest version") : when(v.created_at)} · v{v.version}
                </span>
                <span className="history-row-meta">
                  {v.author && <span className="history-row-author">{v.author}</span>}
                  {v.label && (
                    <span className="history-badge label" title={t.t("This version's label.")}>
                      <Tag className="icon-lede" size={ICON.xs} />
                      {v.label}
                    </span>
                  )}
                  {published?.version === v.version && (
                    <span className="history-badge live" title={t.t("The live version — the one new events play.")}>
                      <Rocket className="icon-lede" size={ICON.xs} />
                      {t.t("Live version")}
                    </span>
                  )}
                </span>
              </Button>
              <Button variant="ghost" size="sm" className="history-label-btn" onClick={() => onLabel(v)} title={t.t("Name this version so it's easy to find later.")}>
                <Tag size={ICON.xs} />
                {v.label ? t.t("Rename label") : t.t("Label")}
              </Button>
              {published?.version !== v.version && (
                <Button className="history-makelive" onClick={() => onMakeLive(v)} disabled={publishing} title={t.t("Make this the live version — new events play it from now on.")}>
                  <Rocket size={ICON.xs} />
                  {t.t("Publish this version")}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
