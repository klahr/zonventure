import { hostedSv } from "@zonventure/hosted";
import { trailSv } from "@zonventure/trail";
import classic from "../../../../internal/server/web/locales/web/sv.json";
import sv from "./locales/sv.json";
import contentSv from "./locales/content/sv.json";

/**
 * The Swedish catalogs, loaded by i18n.tsx with a dynamic import() only
 * when Swedish is needed, so they stay out of the entry chunk an English
 * arranger downloads.
 *
 * Three layers, later ones winning: the classic console's catalog (same
 * English keys, so a ported screen keeps its translations), one file per
 * ported area under locales/sv/ (so areas are translated without
 * touching each other's files), and this app's own sv.json. The hosted
 * views' and the simple creator's strings (@zonventure/hosted,
 * @zonventure/trail) come first.
 */
const areas = import.meta.glob<Record<string, string>>("./locales/sv/*.json", { eager: true, import: "default" });

export const ui: Record<string, string> = { ...hostedSv, ...trailSv, ...(classic as Record<string, string>), ...Object.assign({}, ...Object.values(areas)), ...sv };

// Content words that read differently as UI ("Solved": "Lösta", a count) win here.
export const content: Record<string, string> = { ...ui, ...contentSv };
