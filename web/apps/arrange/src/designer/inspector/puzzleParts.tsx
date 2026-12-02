import type { AnswerOf, Graph, Hint, Matcher, MatcherKind, Node, Output, PuzzleConfig, Response, Trigger } from "@zonventure/graph";
import { isGraded, matcherLabel, usesMatchers } from "@zonventure/graph";
import { Plus, Trash2 } from "lucide-react";
import { useT } from "../../i18n.tsx";
import { BlocksEditor } from "../BlocksEditor.tsx";
import { TRIGGER } from "../dz/concepts.tsx";
import { Button, ICON } from "../dz/ui.tsx";
import { Field, ZoneSelect, type StepEdit, type ZoneHere } from "../fields.tsx";
import { MarkdownArea } from "../MarkdownArea.tsx";
import { MediaEditor } from "../MediaEditor.tsx";
import { zoneName } from "../zones.ts";
import { answerPart, type AnswerCtx } from "./answerParts.tsx";
import { ListEditor, NumberField, SumNone, SumRow, clip, fmtSecs, withOptional, type Part, type T } from "./shared.tsx";

/** What each part of a puzzle's settings is built from. */
interface PuzzleCtx extends AnswerCtx {
  onEdit: StepEdit;
}

/** A puzzle's settings, part by part, in the order the inspector shows them. */
export function puzzleParts(node: Node, cfg: PuzzleConfig, graph: Graph, onChange: (c: PuzzleConfig) => void, onEdit: StepEdit, t: T, openPart: (id: string) => void): Part[] {
  const ctx: PuzzleCtx = { node, cfg, graph, onChange, onEdit, t, openPart };
  return [contentPart(ctx), answerPart(ctx), outputsPart(ctx), responsesPart(ctx), hintsPart(ctx), rulesPart(ctx)];
}

/** What the team sees: the puzzle's blocks. */
function contentPart({ node, cfg, graph, onChange, onEdit, t }: PuzzleCtx): Part {
  return {
    id: "content",
    title: t.t("What the team sees"),
    editor: (
      <>
        <BlocksEditor node={{ ...node, puzzle: cfg }} graph={graph} blocks={cfg.blocks} textLabel={t.t("Text")} onChange={(blocks) => onChange(withOptional({ ...cfg }, "blocks", blocks.length ? blocks : undefined))} onEdit={onEdit} />
        <p className="field__hint">{t.t("Shown in this order, above the answer. A team only receives pictures and sounds once it reaches this step.")}</p>
      </>
    ),
  };
}

// --- routes ------------------------------------------------------------------

const TRIGGERS: { t: Trigger; label: string }[] = [
  { t: "answer", label: "Correct answer" },
  { t: "attempts", label: "After N wrong guesses" },
  { t: "timeout", label: "Time runs out" },
  { t: "skipped", label: "Team skips" },
  { t: "missing", label: "Not carrying the items" },
];

/** Answer kinds whose answer routes are taken by finishing, not by matching what was typed. */
const FINISHED_BY_KIND = new Set(["tiles", "order", "lock", "search", "questions", "tasks", "items", "keys"]);

/** Answers and next steps: the puzzle's routes out, and what takes each. */
function outputsPart({ cfg, graph, onChange, t }: PuzzleCtx): Part {
  const outputs = cfg.outputs ?? [];
  const answer = cfg.answer;
  const setOutput = (i: number, o: Output) => onChange({ ...cfg, outputs: outputs.map((x, j) => (j === i ? o : x)) });

  const addOutput = (trigger: Trigger) => {
    const taken = new Set(outputs.map((o) => o.port));
    let port: string = trigger;
    for (let i = 2; taken.has(port); i++) port = `${trigger}-${i}`;
    const o: Output = { port, label: TRIGGERS.find((x) => x.t === trigger)!.label, trigger };
    if (trigger === "answer") o.matchers = [{ kind: "exact", value: "" }];
    if (trigger === "attempts") o.after_attempts = 3;
    const next = { ...cfg, outputs: [...outputs, o] };
    // A timeout or skip route is meaningless without its threshold; set a
    // sensible one rather than hand the author a validation error.
    if (trigger === "timeout" && !cfg.time_limit_seconds) next.time_limit_seconds = 300;
    if (trigger === "skipped" && !cfg.skip_after_guesses && !cfg.skip_after_seconds) {
      next.skip_after_guesses = 3;
      next.skip_after_seconds = 120;
    }
    onChange(next);
  };

  const triggerLabel = (o: Output) => t.t(TRIGGERS.find((x) => x.t === o.trigger)?.label ?? o.trigger);
  return {
    id: "routes",
    title: t.t("Answers and next steps"),
    hint:
      answer?.kind === "choice"
        ? t.t("Where the team goes next. Each route gets its own dot on the card, to connect to a different step. An option no route takes counts as a wrong answer.")
        : t.t("Where the team goes next. Each route gets its own dot on the card, to connect to a different step."),
    count: outputs.length,
    ports: true,
    summary: (
      <>
        {outputs.map((o, i) => {
          const accepts =
            o.trigger !== "answer"
              ? o.trigger === "attempts"
                ? t.t("after {{n}} wrong guesses", { n: o.after_attempts ?? 0 })
                : triggerLabel(o)
              : (answer && FINISHED_BY_KIND.has(answer.kind)) || isGraded(answer)
                ? triggerLabel(o)
                : answer?.kind === "choice" && choiceParts(answer, o.matchers)?.some(Boolean)
                  ? choiceParts(answer, o.matchers)!.map((v, k) => answer.fields[k]!.options.find((x) => x.value === v)?.label || v || "–").join(" · ")
                  : (o.matchers ?? []).map(matcherLabel).join(" / ") || t.t("no answer yet");
          const extra = [o.points ? t.t("{{n}} p", { n: o.points }) : "", o.zone ? (o.inverted ? t.t("outside {{zone}}", { zone: zoneName(graph, o.zone) }) : t.t("in {{zone}}", { zone: zoneName(graph, o.zone) })) : ""]
            .filter(Boolean)
            .join(" · ");
          return (
            <SumRow key={i} label={o.label || o.port}>
              {accepts}
              {extra && <span className="isum__extra"> · {extra}</span>}
            </SumRow>
          );
        })}
      </>
    ),
    editor: (
      <>
        {outputs.map((o, i) => (
          <div key={i} className="box">
            <div className="box__row box__row--wrap box__row--route">
              <input
                className="field__input"
                value={o.label ?? ""}
                placeholder={o.port}
                onChange={(e) => setOutput(i, { ...o, label: e.target.value })}
                aria-label={t.t("Route label")}
              />
              <select className="field__input" value={o.trigger} onChange={(e) => setOutput(i, { ...o, trigger: e.target.value as Trigger })} aria-label={t.t("When")}>
                {TRIGGERS.filter((x) => x.t !== "missing" || answer?.kind === "items" || o.trigger === "missing").map((x) => (
                  <option key={x.t} value={x.t}>
                    {t.t(x.label)}
                  </option>
                ))}
              </select>
              <Button
                type="button"
                variant="ghost" size="icon" className="danger"
                disabled={outputs.length <= 1}
                title={outputs.length <= 1 ? t.t("A puzzle needs at least one way out.") : undefined}
                onClick={() => onChange({ ...cfg, outputs: outputs.filter((_, j) => j !== i) })}
                aria-label={t.t("Remove")}
             >
                <Trash2 size={ICON.sm} />
              </Button>
            </div>

            {o.trigger === "missing" && (
              <p className="field__hint">
                {t.t("While the team lacks an item the slots need, the phone offers this route as a button with its label. The puzzle stays unanswered, so it is shown again when the team comes back.")}
              </p>
            )}

            {o.trigger === "answer" && (
              <>
                {answer?.kind === "tiles" ? (
                  <p className="field__hint">{t.t("Taken when the picture is whole.")}</p>
                ) : answer?.kind === "order" ? (
                  <p className="field__hint">{t.t("Taken when the cards are in order. Only the first such route is ever taken.")}</p>
                ) : answer?.kind === "lock" ? (
                  <p className="field__hint">{t.t("Taken for the combination set above: {{combo}}", { combo: (o.matchers?.[0]?.value ?? "").split("|").join(" · ") })}</p>
                ) : isGraded(answer) ? (
                  <p className="field__hint">{t.t("Always taken when the form is sent in; its points are shared between the questions answered right.")}</p>
                ) : answer?.kind === "search" ? (
                  <p className="field__hint">{t.t("Taken when the team searches inside this route's zone. Without a zone, it is taken anywhere else.")}</p>
                ) : answer?.kind === "questions" ? (
                  <p className="field__hint">{t.t("Taken when every question is answered and the team continues. Only the first such route is ever taken.")}</p>
                ) : answer?.kind === "tasks" ? (
                  <p className="field__hint">{t.t("Taken when the last task is done. Only the first such route is ever taken.")}</p>
                ) : answer?.kind === "items" ? (
                  <p className="field__hint">{t.t("Taken when every slot holds its item. Only the first such route is ever taken.")}</p>
                ) : answer?.kind === "choice" && choiceParts(answer, o.matchers) ? (
                  <ChoiceRoute choice={answer} matchers={o.matchers ?? []} onChange={(matchers) => setOutput(i, { ...o, matchers })} />
                ) : (
                  <MatcherList matchers={o.matchers ?? []} onChange={(matchers) => setOutput(i, { ...o, matchers })} />
                )}
                <div className="box__row">
                  <NumberField label={t.t("Points")} value={o.points} onChange={(points) => setOutput(i, withOptional({ ...o }, "points", points))} />
                </div>
                {/* A search's routes are chosen by where the team stands, so
                    their zone is the point; elsewhere it is rarely needed. */}
                <details className="box__more" open={!!o.zone || answer?.kind === "search"}>
                  <summary>{t.t("Only counts in a zone")}</summary>
                  <ZoneSelect
                    graph={graph}
                    label={t.t("Only counts…")}
                    value={o.zone}
                    onChange={(zone) => setOutput(i, withOptional({ ...o }, "zone", zone))}
                  />
                  {o.zone && (
                    <label className="check">
                      <input type="checkbox" checked={!!o.inverted} onChange={(e) => setOutput(i, { ...o, inverted: e.target.checked })} />
                      {t.t("…when the team is NOT inside it")}
                    </label>
                  )}
                </details>
              </>
            )}
            {o.trigger === "attempts" && (
              <NumberField label={t.t("After this many wrong guesses")} value={o.after_attempts} onChange={(n) => setOutput(i, withOptional({ ...o }, "after_attempts", n))} />
            )}
          </div>
        ))}
        <div className="add-row">
          {answer?.kind !== "tiles" && answer?.kind !== "order" && answer?.kind !== "questions" && (
            <button type="button" className={`add-btn concept--${TRIGGER.answer}`} onClick={() => addOutput("answer")}>
              <Plus size={ICON.sm} aria-hidden="true" />
              {answer?.kind === "search" ? t.t("Another place") : t.t("Another answer")}
            </button>
          )}
          <button type="button" className={`add-btn concept--${TRIGGER.attempts}`} onClick={() => addOutput("attempts")}>
            <Plus size={ICON.sm} aria-hidden="true" />
            {t.t("After wrong guesses")}
          </button>
          <button type="button" className={`add-btn concept--${TRIGGER.timeout}`} onClick={() => addOutput("timeout")}>
            <Plus size={ICON.sm} aria-hidden="true" />
            {t.t("When time runs out")}
          </button>
          <button type="button" className={`add-btn concept--${TRIGGER.skipped}`} onClick={() => addOutput("skipped")}>
            <Plus size={ICON.sm} aria-hidden="true" />
            {t.t("When the team skips")}
          </button>
        </div>
      </>
    ),
  };
}

const MATCHERS: { k: MatcherKind; label: string }[] = [
  { k: "exact", label: "Exactly" },
  { k: "contains", label: "Contains" },
  { k: "regex", label: "Pattern (regex)" },
  { k: "interval", label: "Number between" },
  { k: "near", label: "Number near (partial credit)" },
  { k: "set", label: "Several of a list" },
  { k: "anything", label: "Anything" },
];

/**
 * A choice route's one exact answer as the option picked per question,
 * "" for one not picked yet. Undefined when the route accepts something
 * the options can't show, which keeps the plain matcher list.
 */
function choiceParts(choice: AnswerOf<"choice">, matchers: Matcher[] | undefined): string[] | undefined {
  const ms = matchers ?? [];
  if (ms.length > 1 || (ms[0] && ms[0].kind !== "exact")) return undefined;
  const value = ms[0]?.value ?? "";
  const parts = value ? value.split("|") : choice.fields.map(() => "");
  if (parts.length !== choice.fields.length) return undefined;
  return parts.every((v, k) => !v || choice.fields[k]!.options.some((o) => o.value === v)) ? parts : undefined;
}

/** The option that takes a choice route, picked by its label; the value is what is stored. */
function ChoiceRoute({ choice, matchers, onChange }: { choice: AnswerOf<"choice">; matchers: Matcher[]; onChange: (m: Matcher[]) => void }) {
  const t = useT();
  const parts = choiceParts(choice, matchers)!;
  const set = (k: number, v: string) => {
    const next = parts.map((x, j) => (j === k ? v : x));
    onChange([{ ...matchers[0], kind: "exact", value: next.join("|") }]);
  };
  return (
    <>
      {choice.fields.map((f, k) => (
        <select key={k} className="field__input" value={parts[k]} onChange={(e) => set(k, e.target.value)} aria-label={f.label || t.t("Option")}>
          <option value="">{t.t("Choose an option…")}</option>
          {f.options.map((o) => (
            <option key={o.value} value={o.value}>
              {(f.label && choice.fields.length > 1 ? f.label + ": " : "") + (o.label || o.value)}
            </option>
          ))}
        </select>
      ))}
    </>
  );
}

/** Every way an answer route accepts a typed answer; the switch step's cases use it too. */
export function MatcherList({ matchers, onChange }: { matchers: Matcher[]; onChange: (m: Matcher[]) => void }) {
  const t = useT();
  return (
    <ListEditor<Matcher>
      items={matchers}
      make={() => ({ kind: "exact", value: "" })}
      onChange={onChange}
      render={(m, set) => (
        <div className="box__row box__row--wrap">
          <select className="field__input" value={m.kind} onChange={(e) => set({ kind: e.target.value as MatcherKind })} aria-label={t.t("Accept")}>
            {MATCHERS.map((x) => (
              <option key={x.k} value={x.k}>
                {t.t(x.label)}
              </option>
            ))}
          </select>
          {(m.kind === "exact" || m.kind === "contains" || m.kind === "regex") && (
            <input className="field__input" value={m.value ?? ""} placeholder={t.t("answer")} onChange={(e) => set({ ...m, value: e.target.value })} aria-label={t.t("Answer")} />
          )}
          {m.kind === "interval" && (
            <>
              <NumberField label={t.t("From")} value={m.low} onChange={(n) => set(withOptional({ ...m }, "low", n))} />
              <NumberField label={t.t("To")} value={m.high} onChange={(n) => set(withOptional({ ...m }, "high", n))} />
            </>
          )}
          {m.kind === "near" && (
            <>
              <NumberField label={t.t("Target")} value={m.target} onChange={(n) => set(withOptional({ ...m }, "target", n))} />
              <NumberField label={t.t("± for no credit")} value={m.tolerance} onChange={(n) => set(withOptional({ ...m }, "tolerance", n))} />
            </>
          )}
          {m.kind === "set" && (
            <>
              <input
                className="field__input"
                value={(m.members ?? []).join(", ")}
                placeholder={t.t("red, green, blue")}
                onChange={(e) => set({ ...m, members: e.target.value.split(",").map((s) => s.trim()).filter(Boolean) })}
                aria-label={t.t("Members")}
              />
              <NumberField label={t.t("How many needed")} value={m.required} onChange={(n) => set(withOptional({ ...m }, "required", n))} />
              <label className="check">
                <input type="checkbox" checked={!!m.ordered} onChange={(e) => set(withOptional({ ...m }, "ordered", e.target.checked || undefined))} />
                {t.t("In order")}
              </label>
            </>
          )}
        </div>
      )}
      addLabel={t.t("Also accept")}
    />
  );
}

// --- replies, hints, rules ---------------------------------------------------

/** Wrong-answer replies, each from its number of wrong guesses on. */
function responsesPart({ cfg, onChange, t }: PuzzleCtx): Part {
  const responses = cfg.responses ?? [];
  return {
    id: "replies",
    title: t.t("Wrong-answer replies"),
    hint: t.t("Shown after a wrong guess. Each applies from its number of wrong guesses on; the last repeats."),
    count: responses.length || undefined,
    summary: responses.length ? (
      <>
        {responses.map((r, i) => (
          <SumRow
            key={i}
            label={[t.t("From guess {{n}}", { n: r.after_attempts ?? 1 }), r.lockout_seconds ? t.t("locks {{time}}", { time: fmtSecs(t, r.lockout_seconds) }) : ""]
              .filter(Boolean)
              .join(" · ")}
          >
            {clip(r.text) || <SumNone>{t.t("empty")}</SumNone>}
          </SumRow>
        ))}
      </>
    ) : (
      <SumNone>{t.t("None — the team sees the standard reply")}</SumNone>
    ),
    editor: (
      <ListEditor<Response>
        items={responses}
        make={() => ({ after_attempts: responses.length + 1, text: "" })}
        onChange={(next) => onChange(withOptional({ ...cfg }, "responses", next.length ? next : undefined))}
        render={(r, set) => (
          <div className="box__row">
            <NumberField label={t.t("From guess")} value={r.after_attempts} onChange={(n) => set(withOptional({ ...r }, "after_attempts", n))} />
            <input className="field__input" value={r.text} placeholder={t.t("Not quite…")} onChange={(e) => set({ ...r, text: e.target.value })} aria-label={t.t("Reply")} />
            <NumberField label={t.t("Lockout (s)")} value={r.lockout_seconds} onChange={(n) => set(withOptional({ ...r }, "lockout_seconds", n))} />
          </div>
        )}
        addLabel={t.t("Add reply")}
      />
    ),
  };
}

/** Hints the team can open, each after a delay and perhaps for points. */
function hintsPart({ cfg, onChange, t }: PuzzleCtx): Part {
  const hints = cfg.hints ?? [];
  return {
    id: "hints",
    title: t.t("Hints"),
    count: hints.length || undefined,
    summary: hints.length ? (
      <>
        {hints.map((h, i) => (
          <SumRow key={i} label={[t.t("after {{time}}", { time: fmtSecs(t, h.delay_seconds ?? 0) }), h.cost ? t.t("−{{n}} p", { n: h.cost }) : ""].filter(Boolean).join(" · ")}>
            {clip(h.text) || <SumNone>{t.t("empty")}</SumNone>}
          </SumRow>
        ))}
      </>
    ) : (
      <SumNone>{t.t("None")}</SumNone>
    ),
    editor: (
      <ListEditor<Hint>
        items={hints}
        make={() => ({ text: "", delay_seconds: 120 })}
        onChange={(next) => onChange(withOptional({ ...cfg }, "hints", next.length ? next : undefined))}
        render={(h, set) => (
          <>
            <Field label={t.t("Hint")}>
              <MarkdownArea className="field__input" rows={2} value={h.text} onChange={(e) => set({ ...h, text: e.target.value })} aria-label={t.t("Hint")} />
            </Field>
            <div className="box__row">
              <NumberField label={t.t("Available after (s)")} value={h.delay_seconds} onChange={(n) => set(withOptional({ ...h }, "delay_seconds", n))} />
              <NumberField label={t.t("Costs points")} value={h.cost} onChange={(n) => set(withOptional({ ...h }, "cost", n))} />
            </div>
            <MediaEditor media={h.media} onChange={(media) => set(withOptional({ ...h }, "media", media))} />
          </>
        )}
        addLabel={t.t("Add hint")}
      />
    ),
  };
}

/** The settings most puzzles never need: the digest names only what is set. */
function rulesPart({ node, cfg, graph, onChange, onEdit, t }: PuzzleCtx): Part {
  const answer = cfg.answer;
  const rules = [
    cfg.zone && [t.t("Answerable"), t.t("inside {{zone}}", { zone: zoneName(graph, cfg.zone) })],
    cfg.time_limit_seconds && [t.t("Time limit"), fmtSecs(t, cfg.time_limit_seconds)],
    cfg.lockout_seconds && [t.t("Lockout after wrong"), fmtSecs(t, cfg.lockout_seconds)],
    (cfg.skip_after_guesses || cfg.skip_after_seconds) && [
      t.t("Skip"),
      [cfg.skip_after_guesses ? t.t("after {{n}} guesses", { n: cfg.skip_after_guesses }) : "", cfg.skip_after_seconds ? t.t("after {{time}}", { time: fmtSecs(t, cfg.skip_after_seconds) }) : ""].filter(Boolean).join(t.t(" and ")),
    ],
    cfg.repeatable && answer?.kind !== "search" && [t.t("Coming back"), t.t("asked again")],
    cfg.unanimous && [t.t("Unanimous"), t.t("every player gives the answer")],
    cfg.by && [t.t("Answered by"), graph.roles?.find((r) => r.slug === cfg.by)?.name || cfg.by],
  ].filter((x): x is string[] => !!x);
  return {
    id: "rules",
    title: t.t("Place, time limits, skipping"),
    summary: rules.length ? (
      <>
        {rules.map(([label, value]) => (
          <SumRow key={label} label={label}>
            {value}
          </SumRow>
        ))}
      </>
    ) : (
      <SumNone>{t.t("Anywhere, no time limit, no skipping")}</SumNone>
    ),
    editor: (
      <>
        <ZoneSelect
          graph={graph}
          label={t.t("Only answerable inside a zone")}
          value={cfg.zone}
          onChange={(zone) => onChange(withOptional({ ...cfg }, "zone", zone))}
          here={puzzleHere(node, graph, onEdit, t)}
        />
        <div className="box__row box__row--wrap">
          <NumberField label={t.t("Time limit (s)")} value={cfg.time_limit_seconds} onChange={(n) => onChange(withOptional({ ...cfg }, "time_limit_seconds", n))} />
          <NumberField label={t.t("Lockout after wrong (s)")} value={cfg.lockout_seconds} onChange={(n) => onChange(withOptional({ ...cfg }, "lockout_seconds", n))} />
        </div>
        <div className="box__row box__row--wrap">
          <NumberField label={t.t("Skip after guesses")} value={cfg.skip_after_guesses} onChange={(n) => onChange(withOptional({ ...cfg }, "skip_after_guesses", n))} />
          <NumberField label={t.t("…and after (s)")} value={cfg.skip_after_seconds} onChange={(n) => onChange(withOptional({ ...cfg }, "skip_after_seconds", n))} />
        </div>
        <label className="check">
          <input type="checkbox" checked={!!cfg.repeatable} onChange={(e) => onChange(withOptional({ ...cfg }, "repeatable", e.target.checked || undefined))} />
          {t.t("Ask again if the team comes back")}
        </label>
        {(graph.roles ?? []).length > 0 && !cfg.unanimous && answer?.kind !== "keys" && (
          <Field label={t.t("Only this role can answer")}>
            <select className="field__input" value={cfg.by ?? ""} onChange={(e) => onChange(withOptional({ ...cfg }, "by", e.target.value || undefined))}>
              <option value="">{t.t("— anyone on the team —")}</option>
              {(graph.roles ?? []).map((r) => (
                <option key={r.slug} value={r.slug}>
                  {r.name || r.slug}
                </option>
              ))}
            </select>
          </Field>
        )}
        {usesMatchers(cfg) && !cfg.by && !cfg.quiet && (
          <>
            <label className="check">
              <input type="checkbox" checked={!!cfg.unanimous} onChange={(e) => onChange(withOptional({ ...cfg }, "unanimous", e.target.checked || undefined))} />
              {t.t("Every player must give the answer")}
            </label>
            <p className="field__hint">
              {t.t("Each player answers on their own phone, and the answer counts once all of them have given one that leads the same way. Until then the phones say how many agree. A player alone answers for the team.")}
            </p>
          </>
        )}
      </>
    ),
  };
}

/** "Mark where I stand" for a puzzle: the new zone and the puzzle's gate on it, in one edit. */
function puzzleHere(node: Node, graph: Graph, onEdit: StepEdit, t: T): ZoneHere {
  return {
    name: node.title || t.t("Puzzle"),
    set: (zones, slug) => onEdit({ ...graph, zones }, (n) => ({ ...n, puzzle: { ...n.puzzle!, zone: slug } })),
  };
}
