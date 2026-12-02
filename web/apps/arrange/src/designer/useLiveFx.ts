import { useCallback, useEffect, useState } from "react";
import type { Graph } from "@zonventure/graph";
import type { useT } from "../i18n.tsx";
import { peerColor } from "../ui/presence.tsx";
import type { LiveFx } from "./Canvas.tsx";

/** How long steps someone else changed stay highlighted. */
const CHANGED_MS = 8000;
/** How long arrivals, removals and new wires animate. */
const FX_MS = 1400;
/** How long, and how many, of others' doings the ticker shows. */
const TICKER_MS = 20_000;
const TICKER_MAX = 4;

/** Who saved what someone else did: graph_saved, and their peer. */
export interface Saver {
  saved_at: string;
  by: string;
  user_id: number;
  assistant: boolean;
  touched?: string[];
  note?: string;
  /** Their presence peer, when known: whom following follows. */
  peer: string;
}

export interface TickerEntry {
  id: number;
  at: number;
  color: string;
  assistant: boolean;
  text: string;
  note: string;
  /** The step to go to. */
  slug: string | null;
}

/** The steps of `next` that are new or differ from `prev`. */
function changedSlugs(prev: Graph | null, next: Graph): Set<string> {
  const before = new Map((prev?.nodes ?? []).map((n) => [n.slug, JSON.stringify(n)]));
  return new Set(next.nodes.filter((n) => before.get(n.slug) !== JSON.stringify(n)).map((n) => n.slug));
}

/**
 * What others did, shown as it happens: the steps they changed glow in
 * their colour for a while, arrivals, removals and new wires animate, and
 * a short ticker says it in words.
 */
export function useLiveFx(t: ReturnType<typeof useT>, onSaved: (slug: string, peer: string) => void) {
  // Steps someone else just changed, highlighted for a moment in their colour.
  const [changed, setChanged] = useState<Map<string, string>>(() => new Map());
  // Their arrivals, removals and wires, animated; fxSeq counts the saves shown.
  const [fx, setFx] = useState<LiveFx | null>(null);
  const [fxSeq, setFxSeq] = useState(0);
  // What others did lately, in words.
  const [ticker, setTicker] = useState<TickerEntry[]>([]);

  /**
   * Shows what someone else just did: the steps they changed glow in
   * their colour, new ones pop in, removed ones fade out where they were,
   * new wires draw themselves, and the ticker says it in words.
   */
  const show = useCallback(
    (prev: Graph | null, next: Graph, who: Saver) => {
      const color = peerColor({ user_id: who.user_id, kind: who.assistant ? "assistant" : "human" });
      const touched = changedSlugs(prev, next);
      const before = new Set((prev?.nodes ?? []).map((n) => n.slug));
      const after = new Set(next.nodes.map((n) => n.slug));
      const arrived = new Set([...after].filter((x) => !before.has(x)));
      const leaving = (prev?.nodes ?? []).filter((n) => !after.has(n.slug));
      const wires = new Set((prev?.edges ?? []).map((e) => `${e.from}:${e.from_port}>${e.to}`));
      const wired = new Set(next.edges.filter((e) => !wires.has(`${e.from}:${e.from_port}>${e.to}`)).map((e) => `${e.from}:${e.from_port}`));
      setChanged(new Map([...touched].map((x) => [x, color])));
      setFx({ arrived, leaving, wired });
      setFxSeq((n) => n + 1);

      const title = (g: Graph | null, x: string) => g?.nodes.find((n) => n.slug === x)?.title || x;
      const name = who.assistant ? t.t("{{name}}'s assistant", { name: who.by }) : who.by;
      const edited = [...touched].filter((x) => !arrived.has(x));
      const text =
        arrived.size + leaving.length + edited.length === 0
          ? wired.size
            ? t.t("{{name}} rewired the flow", { name })
            : t.t("{{name}} saved", { name })
          : arrived.size + leaving.length + edited.length > 1
            ? t.t("{{name}} changed {{n}} steps", { name, n: arrived.size + leaving.length + edited.length })
            : arrived.size
              ? t.t("{{name}} added “{{step}}”", { name, step: title(next, [...arrived][0]!) })
              : leaving.length
                ? t.t("{{name}} removed “{{step}}”", { name, step: leaving[0]!.title || leaving[0]!.slug })
                : t.t("{{name}} changed “{{step}}”", { name, step: title(next, edited[0]!) });
      const go = [...arrived][0] ?? edited[0] ?? null;
      setTicker((ts) => [{ id: Date.now() + Math.random(), at: Date.now(), color, assistant: who.assistant, text, note: who.note || "", slug: go }, ...ts].slice(0, TICKER_MAX));
      if (go) onSaved(go, who.peer);
    },
    [t, onSaved],
  );

  /** News that is not a save — a comment, a status — for the ticker. */
  const tell = useCallback((e: { color: string; assistant: boolean; text: string; slug: string | null }) => {
    // The same news again within moments — two reactions — says nothing new.
    setTicker((ts) =>
      ts[0]?.text === e.text && Date.now() - ts[0].at < 10_000
        ? ts
        : [{ id: Date.now() + Math.random(), at: Date.now(), note: "", ...e }, ...ts].slice(0, TICKER_MAX),
    );
  }, []);

  useEffect(() => {
    if (!changed.size) return;
    const id = setTimeout(() => setChanged(new Map()), CHANGED_MS);
    return () => clearTimeout(id);
  }, [changed]);
  useEffect(() => {
    if (!fx) return;
    const id = setTimeout(() => setFx(null), FX_MS);
    return () => clearTimeout(id);
  }, [fx]);
  useEffect(() => {
    if (!ticker.length) return;
    const id = setTimeout(() => setTicker((ts) => ts.filter((x) => Date.now() - x.at < TICKER_MS)), 1000);
    return () => clearTimeout(id);
  }, [ticker]);

  return { changed, fx, fxSeq, ticker, show, tell };
}
