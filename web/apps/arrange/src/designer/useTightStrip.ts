import { useCallback, useRef, useState } from "react";

/**
 * Whether the toolbar's scrolling strip has run out of room for its
 * labels — beside the editing language and the issue counts it can at
 * any width — so it shows icons rather than a label cut off.
 */
export function useTightStrip(): [(el: HTMLDivElement | null) => void, boolean] {
  const [tight, setTight] = useState(false);
  const observer = useRef<ResizeObserver | null>(null);
  const ref = useCallback((el: HTMLDivElement | null) => {
    observer.current?.disconnect();
    observer.current = null;
    if (!el || typeof ResizeObserver === "undefined") return;
    // The width the labels need, measured while they show.
    let full = 0;
    const fit = () => {
      if (!el.classList.contains("is-tight")) {
        full = el.scrollWidth;
        if (full > el.clientWidth) setTight(true);
      } else if (el.clientWidth >= full) setTight(false);
    };
    const o = new ResizeObserver(fit);
    o.observe(el);
    for (const c of Array.from(el.children)) o.observe(c);
    observer.current = o;
  }, []);
  return [ref, tight];
}
