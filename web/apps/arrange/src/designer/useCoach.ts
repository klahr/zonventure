import { useCallback, useEffect, useState } from "react";
import { loadCoach, saveCoach, type CoachProgress } from "./coach.ts";
import { loadTutorial, saveTutorial, type TutorialState, type TutorialStep } from "./tutorial.ts";

/**
 * The tutorials' progress in the designer: the phone tutorial's guide
 * when the author follows it on this adventure (per adventure), and the
 * desktop tutorials — which are done and the lesson under way — per
 * account in this browser, loaded once the account is known.
 */
export function useCoach(slug: string, me: number) {
  const [tutorial, setTutorialState] = useState<TutorialState | null>(() => loadTutorial(slug));
  const setTutorial = useCallback(
    (s: TutorialState | null) => {
      setTutorialState(s);
      saveTutorial(slug, s);
    },
    [slug],
  );

  const [coach, setCoachState] = useState<CoachProgress | null>(null);
  const setCoach = useCallback((f: (p: CoachProgress) => CoachProgress) => setCoachState((p) => (p ? f(p) : p)), []);
  useEffect(() => {
    if (me) setCoachState(loadCoach(me));
  }, [me]);
  useEffect(() => {
    if (me && coach) saveCoach(me, coach);
  }, [me, coach]);

  /** The author did x: both the phone guide and the lesson under way take note. */
  const tutorialDid = useCallback(
    (x: TutorialStep) => {
      setTutorialState((s) => {
        if (!s || s.done.includes(x)) return s;
        const next = { ...s, done: [...s.done, x] };
        saveTutorial(slug, next);
        return next;
      });
      setCoach((p) => (p.run && !p.run.flags.includes(x) ? { ...p, run: { ...p.run, flags: [...p.run.flags, x] } } : p));
    },
    [slug, setCoach],
  );

  return { tutorial, setTutorial, coach, setCoach, tutorialDid };
}
