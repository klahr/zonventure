import { useEffect } from "react";
import { moveNode, neighbour, nodeBySlug, type Direction, type Graph } from "@zonventure/graph";

/** What the designer's keyboard shortcuts act on. */
export interface DesignerKeys {
  graph: Graph | null;
  selected: string | null;
  readOnly: boolean;
  change: (g: Graph) => void;
  /** "a": the next step. */
  addNext: () => void;
  saveNow: () => Promise<boolean>;
  undo: () => void;
  redo: () => void;
  /** "?": the keyboard help. */
  openHelp: () => void;
  /** "/": the step search. */
  openSearch: () => void;
  /** Ctrl/Cmd+K: the quick-add palette, on the canvas. */
  openPalette: () => void;
  /** Moving the selection along the flow: select the step and bring it into view. */
  moveTo: (slug: string) => void;
}

/**
 * The designer's keyboard: "?" help, "/" search, "a" add, Ctrl/Cmd+S/K/Z/Y,
 * and h/j/k/l or the arrows to walk the flow (Shift+arrow moves the step).
 */
export function useDesignerKeys(k: DesignerKeys) {
  const { graph, selected, readOnly, change, addNext, saveNow, undo, redo, openHelp, openSearch, openPalette, moveTo } = k;

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const inField = (e.target as HTMLElement)?.closest?.("input, textarea, select, [contenteditable]");
      const mod = e.ctrlKey || e.metaKey;
      const key = e.key.toLowerCase();
      if (!mod && !inField && e.key === "?") {
        openHelp();
        return;
      }
      if (!mod && !inField && e.key === "/") {
        e.preventDefault();
        openSearch();
        return;
      }
      if (!mod && !inField && !e.altKey && e.key === "a") {
        e.preventDefault();
        addNext();
        return;
      }
      if (!mod) return;
      if (key === "s") {
        // Saving is automatic; Ctrl+S saves now rather than doing nothing.
        e.preventDefault();
        void saveNow();
      } else if (key === "k") {
        e.preventDefault();
        openPalette();
      } else if (!inField && key === "z" && !e.shiftKey) {
        e.preventDefault();
        undo();
      } else if (!inField && (key === "y" || (key === "z" && e.shiftKey))) {
        e.preventDefault();
        redo();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [undo, redo, saveNow, addNext, openHelp, openSearch, openPalette]);

  // h/j/k/l and the arrows move the selection along the flow; Shift+arrow
  // moves the selected step. Captured on the way down, so React Flow's own
  // arrow handling on a focused step never moves it as well.
  useEffect(() => {
    const dirs: Record<string, Direction> = {
      h: "prev", ArrowLeft: "prev", l: "next", ArrowRight: "next", j: "down", ArrowDown: "down", k: "up", ArrowUp: "up",
    };
    const steps: Record<string, [number, number]> = { ArrowLeft: [-20, 0], ArrowRight: [20, 0], ArrowUp: [0, -20], ArrowDown: [0, 20] };
    const onKey = (e: KeyboardEvent) => {
      const dir = dirs[e.key];
      if (!dir || !graph || e.ctrlKey || e.metaKey || e.altKey) return;
      // A control that takes the arrows itself — the outline's move handle — keeps them.
      if ((e.target as HTMLElement)?.closest?.("input, textarea, select, [contenteditable], [data-own-arrows]")) return;
      if (document.querySelector('[aria-modal="true"]')) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.shiftKey) {
        const n = selected ? nodeBySlug(graph, selected) : undefined;
        const d = steps[e.key];
        if (n && d && !readOnly) change(moveNode(graph, n.slug, (n.x ?? 0) + d[0], (n.y ?? 0) + d[1]));
        return;
      }
      const to = neighbour(graph, selected, dir);
      if (to) moveTo(to);
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [graph, selected, readOnly, change, moveTo]);
}
