import { useEffect, useRef, useState } from "react";
import type { Graph } from "@zonventure/graph";

/**
 * The step just added, while it is still selected.
 *
 * A step just added is left alone while the author fills it in: its
 * problems — no prompt yet, no answer — are what "new" means, and a
 * card that opens covered in red reads as a mistake. They appear once
 * the author moves on to another step.
 */
export function useFreshStep(draft: Graph | null, selected: string | null): string | null {
  const [fresh, setFresh] = useState<string | null>(null);
  const knownSlugs = useRef<Set<string> | null>(null);
  useEffect(() => {
    if (!draft) return;
    const now = new Set(draft.nodes.map((n) => n.slug));
    const before = knownSlugs.current;
    knownSlugs.current = now;
    const added = before ? [...now].filter((x) => !before.has(x)) : [];
    if (added.length === 1) setFresh(added[0]!);
  }, [draft]);
  useEffect(() => {
    if (fresh && selected !== fresh) setFresh(null);
  }, [selected, fresh]);
  return fresh;
}
