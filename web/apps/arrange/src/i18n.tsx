import {
  createContext,
  useContext,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { I18n, type Locale } from "@zonventure/i18n";
import { emails } from "@zonventure/api";
import type { Node } from "@zonventure/graph";

/**
 * Catalogs.
 *
 * English is intentionally empty: the key is the English source
 * string, so t("Log in") returns "Log in" under en and an untranslated
 * Swedish key degrades to readable English instead of a bare
 * identifier.
 *
 * Swedish (i18n-sv.ts, several thousand strings) is loaded on demand so
 * it stays out of the entry chunk. The empty placeholder keeps "sv"
 * available for the initial pick and the language picker; i18nReady
 * fills it before the first render when Swedish is the start locale.
 */
const instance = new I18n({ en: {}, sv: {} });
const contentCatalogs: Record<Locale, Record<string, string>> = { en: {}, sv: {} };

let svLoad: Promise<void> | null = null;
function loadSv(): Promise<void> {
  svLoad ??= import("./i18n-sv.ts").then(
    (m) => {
      instance.setCatalog("sv", m.ui);
      contentCatalogs.sv = m.content;
    },
    (e: unknown) => {
      // Forget the failure, so the next need tries again.
      svLoad = null;
      throw e;
    },
  );
  return svLoad;
}
const loadLocale = (locale: Locale): Promise<void> => (locale === "sv" ? loadSv() : Promise.resolve());

/**
 * Settles once the start locale's catalog is in. main.tsx renders after
 * it; a failed load renders the English source text rather than nothing.
 * For anyone else Swedish follows in the background, for contentT on a
 * Swedish adventure.
 */
export const i18nReady: Promise<void> = loadLocale(instance.current()).catch(() => {});
void i18nReady.then(() => setTimeout(() => void loadSv().catch(() => {}), 2000));

/**
 * Text written into the adventure itself, such as a default name players
 * see, goes in the adventure's language, not the author's UI language.
 */
export function contentT(lang: string | undefined): I18n["t"] {
  if (lang === "sv") void loadSv().catch(() => {});
  return lang ? new I18n(contentCatalogs, lang).t : instance.t;
}

/** A new step's default route and group names, in the adventure's language. */
export function routesIn(n: Node, lang: string | undefined): Node {
  const t = contentT(lang);
  if (n.split?.paths) return { ...n, split: { ...n.split, paths: n.split.paths.map((p) => (p.label ? { ...p, label: t(p.label) } : p)) } };
  if (!n.puzzle?.outputs) return n;
  return { ...n, puzzle: { ...n.puzzle, outputs: n.puzzle.outputs.map((o) => (o.label ? { ...o, label: t(o.label) } : o)) } };
}
const I18nContext = createContext(instance);

/** Translate outside a component, in the active locale (a server message, say). */
export const translate = (key: string): string => instance.t(key);

/**
 * A language the signed-in person picked: the console shows it, and the
 * server writes their notifications in it. Only an explicit choice is
 * saved, never the browser's language on load.
 */
export function chooseLocale(locale: Locale): void {
  void loadLocale(locale).then(
    () => instance.setLocale(locale),
    () => {
      /* catalog unreachable: stay in the current language */
    },
  );
  void emails.setMyLanguage(locale).catch(() => {
    /* the next choice tells it again */
  });
}

export function I18nProvider({ children }: { children: ReactNode }) {
  return (
    <I18nContext.Provider value={instance}>{children}</I18nContext.Provider>
  );
}

/**
 * Subscribe to the active locale.
 *
 * useSyncExternalStore rather than state in a provider: the catalog
 * lives outside React, and this re-renders consumers on a locale
 * change without a reload. The old runtime called location.reload(),
 * which is the last thing you want mid-event on a bad connection.
 */
export function useT(): I18n {
  const i18n = useContext(I18nContext);
  useSyncExternalStore(
    (cb) => i18n.subscribe(cb),
    () => i18n.current(),
    () => i18n.current(),
  );
  return i18n;
}
