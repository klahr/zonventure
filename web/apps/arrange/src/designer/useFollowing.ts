import { useCallback, useEffect, useRef, useState } from "react";
import type { Peer } from "../ui/presence.tsx";

/**
 * Following someone: the canvas keeps to their view, or flies to each
 * step an assistant works on. Following ends when they leave, or when
 * the author moves the canvas, picks a step themselves or presses Escape.
 *
 * Following mirrors their inspector too: the step they have open opens
 * here — read-only, as they hold it — and closes when they close it.
 * An assistant's step is the one it last worked on.
 */
export function useFollowing({
  others,
  select,
  inspect,
  showCanvas,
}: {
  others: Peer[];
  /** Opens (or closes, with null) a step in the inspector. */
  select: (slug: string | null) => void;
  /** Turns the right-hand slot to the inspector. */
  inspect: () => void;
  /** Leaves the outline for the canvas. */
  showCanvas: () => void;
}) {
  const [following, setFollowing] = useState<string | null>(null);
  const [flyTo, setFlyTo] = useState<{ slug: string; seq: number } | null>(null);
  const followRef = useRef(following);
  followRef.current = following;
  const followed = others.find((p) => p.id === following) ?? null;

  useEffect(() => {
    if (following && !followed) setFollowing(null);
  }, [following, followed]);
  useEffect(() => {
    if (!following) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setFollowing(null);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [following]);

  const fly = useCallback((slug: string) => setFlyTo((f) => ({ slug, seq: (f?.seq ?? 0) + 1 })), []);
  const follow = useCallback(
    (p: Peer | null) => {
      setFollowing(p?.id ?? null);
      if (p) showCanvas();
      const at = p?.focus ?? p?.touched?.[0];
      if (p?.kind === "assistant" && at) fly(at);
    },
    [showCanvas, fly],
  );
  const stopFollowing = useCallback(() => setFollowing(null), []);
  /** Someone saved a change at slug: fly there when it is them being followed. */
  const followSave = useCallback(
    (slug: string, peer: string) => {
      if (followRef.current && followRef.current === peer) fly(slug);
    },
    [fly],
  );

  const followedStep = followed ? (followed.focus ?? (followed.kind === "assistant" ? followed.touched?.[0] : undefined) ?? null) : null;
  useEffect(() => {
    if (!following) return;
    select(followedStep);
    if (followedStep) inspect();
  }, [following, followedStep, select, inspect]);

  // The author picking or closing a step themselves stops following.
  const choose = useCallback(
    (x: string | null) => {
      if (followRef.current) setFollowing(null);
      select(x);
    },
    [select],
  );

  return { following, followed, flyTo, follow, stopFollowing, followSave, choose };
}
