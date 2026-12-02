import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { adventures } from "@zonventure/api";
import { diffGraphs, type Graph } from "@zonventure/graph";
import { cardTalk, catchUpOf, type CatchUp, type useCollab } from "./Collab.tsx";

type Collab = ReturnType<typeof useCollab>["collab"];

/**
 * What changed since this author last looked: a summary on arriving, the
 * steps they have not seen yet marked on their cards until opened, and
 * what they saw while here counted as seen when they leave.
 */
export function useCatchUp({
  slug,
  ready,
  collab,
  draft,
  draftRef,
  me,
  selected,
}: {
  slug: string;
  ready: boolean;
  collab: Collab;
  draft: Graph | null;
  draftRef: RefObject<Graph | null>;
  me: number;
  selected: string | null;
}) {
  const [unseen, setUnseen] = useState<Set<string>>(() => new Set());
  const [catchUp, setCatchUp] = useState<CatchUp | null>(null);
  const caughtUp = useRef(false);
  useEffect(() => {
    if (caughtUp.current || !ready || !collab || !draft) return;
    caughtUp.current = true;
    const ac = new AbortController();
    adventures
      .getSeen<Graph>(slug, ac.signal)
      .then((seen) => {
        const c = catchUpOf(seen, draftRef.current ?? draft, collab, me, diffGraphs);
        if (c) {
          setCatchUp(c);
          setUnseen(new Set([...c.diff.added, ...c.diff.changed].map((x) => x.slug)));
        }
        return adventures.markSeen(slug);
      })
      .catch(() => {
        /* without it there is just no summary */
      });
  }, [ready, collab, draft, draftRef, slug, me]);
  // What the author saw while here counts as seen when they leave.
  useEffect(() => {
    if (!ready) return;
    const leave = () => void adventures.markSeen(slug, true).catch(() => {});
    window.addEventListener("pagehide", leave);
    return () => {
      window.removeEventListener("pagehide", leave);
      leave();
    };
  }, [ready, slug]);
  useEffect(() => {
    if (selected && unseen.has(selected)) setUnseen((u) => {
      const next = new Set(u);
      next.delete(selected);
      return next;
    });
  }, [selected, unseen]);
  const talk = useMemo(() => cardTalk(collab, unseen, me), [collab, unseen, me]);

  /** The summary is for arriving; once the author edits, it is stale. */
  const staleCatchUp = useCallback(() => setCatchUp(null), []);
  /** The summary dismissed: everything counts as seen. */
  const dismissCatchUp = useCallback(() => {
    setCatchUp(null);
    setUnseen(new Set());
  }, []);

  return { catchUp, talk, staleCatchUp, dismissCatchUp };
}
