import { play } from "@zonventure/api";
import type { Translate } from "@zonventure/play-ui";
import { fmtBytes } from "@zonventure/ui";

/** What the organisers left for the players to download, one link each. */
export function Files({ files, t, locale }: { files: play.EventFile[]; t: Translate; locale?: string }) {
  if (files.length === 0) return null;
  return (
    <section className="app-files" aria-label={t("Files from the organisers")}>
      <h2 className="app-files__title">{t("Files from the organisers")}</h2>
      <ul>
        {files.map((f) => (
          <li key={f.id}>
            <a href={play.fileURL(f.id)} download={f.name}>
              <span className="app-files__name">{f.name}</span>
              <span className="app-files__size">{fmtBytes(f.size, locale)}</span>
            </a>
          </li>
        ))}
      </ul>
    </section>
  );
}
