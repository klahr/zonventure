import { useContext, type ReactNode } from "react";
import type { Answer, AnswerBar, AnswerKind, AnswerOf, ChoiceField, Graph, ItemSlot, LockSymbol, MissingHint, Node, OrderCard, Output, PuzzleConfig } from "@zonventure/graph";
import { ANSWER_KINDS, MAX_CARDS, MAX_SLOTS, MIN_CARDS, isGraded, optionValue, shuffledDeal, usesMatchers, withAnswerKind } from "@zonventure/graph";
import { ArrowDown, ArrowUp, ChevronRight, Plus, Trash2, X } from "lucide-react";
import { useT } from "../../i18n.tsx";
import { Button, ICON } from "../dz/ui.tsx";
import { Field, focusAdded } from "../fields.tsx";
import { AdventureSlug, MediaEditor } from "../MediaEditor.tsx";
import { zoneGroups, zoneName } from "../zones.ts";
import { NumberField, ResourceSelect, SumNone, SumRow, clip, fmtSecs, withOptional, type Part, type T } from "./shared.tsx";

/**
 * How a puzzle is answered: the part of its settings that picks the kind
 * of answer, digests it, and holds that kind's own form.
 */

/** What the answer-kind picker calls each way of answering; "" is typing. */
const ANSWER_KIND_LABEL: Record<AnswerKind | "", string> = {
  "": "Typed in the answer bar",
  scan: "Scanning a QR code only",
  choice: "Options to tap",
  lock: "Combination lock",
  items: "Items from the backpack",
  tiles: "Tile picture",
  order: "Cards to put in order",
  search: "Search by place",
  questions: "Quiz questions on the step",
  tasks: "Tasks: each role does its own part",
  keys: "Two-key launch: every player turns a key",
};

const KEYBOARD_LABEL: Record<NonNullable<AnswerBar["keyboard"]> | "", string> = {
  "": "Automatic — numbers when every answer is one",
  text: "Letters",
  number: "Numbers",
};

const MISSING_LABEL: Record<MissingHint | "", string> = {
  "": "That something is missing",
  name: "Which items are missing",
  none: "Nothing",
};

/** What every answer kind's part is built from. */
export interface AnswerCtx {
  node: Node;
  cfg: PuzzleConfig;
  graph: Graph;
  onChange: (c: PuzzleConfig) => void;
  t: T;
  openPart: (id: string) => void;
}

/** One answer kind's share of the answer part: its title, digest and form. */
export type HowPart = Omit<Part, "id" | "editor"> & { form?: ReactNode };

/**
 * Accepted answers live on each route, so a typed or scanned answer
 * points there rather than letting designers hunt for them here.
 */
function ToRoutes({ openPart }: { openPart: (id: string) => void }) {
  const t = useT();
  return (
    <Button variant="ghost" size="sm" onClick={() => openPart("routes")}>
      {t.t("Set the accepted answers under Answers and next steps")}
      <ChevronRight size={ICON.sm} />
    </Button>
  );
}

/** No answer kind: the team types in the answer bar. */
function barPart({ cfg, onChange, t, openPart }: AnswerCtx): HowPart {
  const bar = cfg.bar ?? {};
  return {
    title: t.t("Answer bar"),
    hint: t.t("The team types its answer in the bar at the bottom. Which answers count is set under Answers and next steps."),
    summary: (
      <>
        <SumRow label={t.t("Answer bar")}>
          {[bar.placeholder ? `“${bar.placeholder}”` : "", bar.button ? `[${bar.button}]` : ""].filter(Boolean).join(" ") || t.t("Default box and Send button")}
        </SumRow>
        <SumRow label={t.t("Keyboard")}>{t.t(KEYBOARD_LABEL[bar.keyboard ?? ""])}</SumRow>
      </>
    ),
    form: (
      <>
        <ToRoutes openPart={openPart} />
        <BarForm cfg={cfg} onChange={onChange} />
        <label className="check" title={t.t("At a children's party, the host can set what this step accepts — the birthday child's favourite animal, say. Mark the question's text as theirs to rewrite too.")}>
          <input
            type="checkbox"
            checked={!!cfg.host_answer}
            onChange={(e) => {
              const next = { ...cfg };
              if (e.target.checked) next.host_answer = true;
              else delete next.host_answer;
              onChange(next);
            }}
          />
          {t.t("A party host may set the answer")}
        </label>
      </>
    ),
  };
}

/** Each answer kind's part, by kind. */
export const ANSWER_KIND_PARTS: { [K in AnswerKind]: (answer: AnswerOf<K>, ctx: AnswerCtx) => HowPart } = {
  scan: (_, { node, cfg, onChange, t, openPart }) => ({
    title: t.t("QR scan"),
    hint: t.t("The answer bar is one scan button. Print the QR code of an accepted answer (below) and hang it at the place. Which codes count is set under Answers and next steps. A team whose camera fails can type the code instead."),
    summary: <SumRow label={t.t("Button")}>{cfg.bar?.button || t.t("Scan the code")}</SumRow>,
    form: (
      <>
        <ToRoutes openPart={openPart} />
        <BarForm cfg={cfg} onChange={onChange} scan />
        <AnswerQRs node={node.slug} cfg={cfg} />
      </>
    ),
  }),

  tiles: (answer, { cfg, onChange, t }) => ({
    title: t.t("Tile puzzle"),
    hint: t.t("The picture is cut into a grid and shuffled. Teams swap pieces until it is whole."),
    summary: (
      <>
        <SumRow label={t.t("Grid")}>{t.t("{{rows}} × {{cols}}", { rows: answer.rows, cols: answer.cols })}</SumRow>
        <SumRow label={t.t("Picture")}>{answer.image ? t.t("added") : <SumNone>{t.t("none yet")}</SumNone>}</SumRow>
      </>
    ),
    form: <TilesForm tiles={answer} onChange={(tiles) => onChange({ ...cfg, answer: tiles })} />,
  }),

  order: (answer, { cfg, onChange, t }) => ({
    title: t.t("Put in order"),
    hint: t.t("The team drags the cards into the order they are listed in here, then tries it. A wrong order gets the wrong-answer replies."),
    count: answer.cards.length,
    summary: (
      <SumRow label={t.t("Right order")}>
        {answer.cards.map((c, i) => c.text || (c.image ? t.t("picture") : t.t("Card {{n}}", { n: i + 1 }))).join(" · ")}
      </SumRow>
    ),
    form: <OrderForm order={answer} onChange={(a) => onChange({ ...cfg, answer: a })} />,
  }),

  search: (answer, { cfg, graph, onChange, t }) => ({
    title: t.t("Search by place"),
    hint: t.t("No typing: the team presses We're here, and the route below whose zone it stands in is taken. Anywhere else, the wrong-answer replies say what it found."),
    summary: (
      <>
        <SumRow label={t.t("Names")}>{answer.group ?? t.t("the zones of the routes")}</SumRow>
        <SumRow label={t.t("Button")}>{cfg.bar?.button || t.t("We're here")}</SumRow>
        <SumRow label={t.t("Again later")}>{cfg.repeatable ? t.t("yes") : t.t("no")}</SumRow>
      </>
    ),
    form: <SearchForm cfg={cfg} search={answer} graph={graph} onChange={onChange} />,
  }),

  choice: (answer, { cfg, onChange, t }) => {
    const graded = isGraded(answer);
    return {
      title: graded ? t.t("Marked form") : t.t("Multiple choice"),
      hint: graded ? t.t("Every question has a right answer. The team sends all of them in at once.") : t.t("The option tapped is the answer the routes below match."),
      count: answer.fields.length,
      summary: (
        <>
          {answer.fields.map((f, i) => (
            <SumRow key={i} label={f.label || t.t("Question {{n}}", { n: i + 1 })}>
              {f.options.map((o) => (o.value === f.answer ? `✓ ${o.label || o.value}` : o.label || o.value)).join(" · ")}
            </SumRow>
          ))}
        </>
      ),
      form: <ChoicesForm cfg={cfg} choice={answer} onChange={onChange} />,
    };
  },

  lock: (answer, { cfg, onChange, t }) => {
    const first = (cfg.outputs ?? []).find((o) => o.trigger === "answer");
    const combo = (first?.matchers?.[0]?.value ?? "").split("|").map((v) => answer.symbols.find((x) => x.value === v)?.label || v);
    return {
      title: t.t("Combination lock"),
      hint: t.t("The team turns each wheel through the same symbols and tries the combination. A wrong one gets the wrong-answer replies."),
      summary: (
        <>
          <SumRow label={t.t("Wheels")}>{answer.wheels}</SumRow>
          <SumRow label={t.t("Opens at")}>{combo.join(" · ")}</SumRow>
        </>
      ),
      form: <LockForm cfg={cfg} lock={answer} onChange={onChange} />,
    };
  },

  items: (answer, { cfg, graph, onChange, t }) => {
    const itemName = (slug: string) => graph.items?.find((x) => x.slug === slug)?.name || slug;
    return {
      title: t.t("Item slots"),
      hint: t.t("The team places items from its backpack in the slots. When every slot holds its item, the first route below is taken. A wrong fill gets the wrong-answer replies and costs nothing."),
      count: answer.slots.length,
      summary: (
        <>
          {answer.slots.map((sl, i) => (
            <SumRow key={i} label={sl.label || t.t("Slot {{n}}", { n: i + 1 })}>
              {sl.item ? itemName(sl.item) : <SumNone>{t.t("no item yet")}</SumNone>}
            </SumRow>
          ))}
          <SumRow label={t.t("Items")}>{answer.keep ? t.t("kept") : t.t("used up")}</SumRow>
          <SumRow label={t.t("Without them")}>
            {t.t(MISSING_LABEL[answer.missing ?? ""])}
            {(cfg.outputs ?? []).some((o) => o.trigger === "missing") ? ` · ${t.t("can leave")}` : ""}
          </SumRow>
        </>
      ),
      form: <ItemsForm graph={graph} slots={answer} onChange={(a) => onChange({ ...cfg, answer: a })} />,
    };
  },

  keys: (answer, { cfg, graph, onChange, t }) => ({
    title: t.t("Two-key launch"),
    hint: t.t("Each player turns their own key on their own phone. When enough keys are turned within the window, the first route below is taken. A team with fewer players needs only as many keys as it has, so one player alone can still finish."),
    summary: (
      <>
        <SumRow label={t.t("Keys")}>{answer.keys ? answer.keys : answer.posts?.length ? t.t("one at each post") : t.t("every player")}</SumRow>
        <SumRow label={t.t("Within")}>{fmtSecs(t, answer.window || 10)}</SumRow>
        {answer.posts?.length ? (
          <SumRow label={t.t("Posts")}>
            {answer.posts
              .map((z, i) => {
                const role = answer.post_roles?.[i];
                const name = role ? (graph.roles ?? []).find((r) => r.slug === role)?.name || role : "";
                return name ? t.t("{{role}} at {{place}}", { role: name, place: zoneName(graph, z) }) : zoneName(graph, z);
              })
              .join(", ")}
          </SumRow>
        ) : null}
      </>
    ),
    form: <KeysForm graph={graph} keys={answer} onChange={(a) => onChange({ ...cfg, answer: a })} />,
  }),

  tasks: (_, { cfg, graph, t }) => {
    const tasks = (cfg.blocks ?? []).flatMap((b) => (b.kind === "task" ? [b] : []));
    return {
      title: t.t("Tasks"),
      hint: t.t("Each role does its own task, from What the team sees, on its own phone and at its own place; the team moves on by the first route below when every task is done."),
      count: tasks.length,
      summary: tasks.length ? (
        <>
          {tasks.map((b) => (
            <SumRow key={b.id} label={graph.roles?.find((r) => r.slug === b.role)?.name || b.role || t.t("no role yet")}>
              {clip(b.text) || <SumNone>{t.t("empty")}</SumNone>}
            </SumRow>
          ))}
        </>
      ) : (
        <SumNone>{t.t("None yet — add a task under What the team sees")}</SumNone>
      ),
    };
  },

  questions: (_, { cfg, t }) => {
    const questions = (cfg.blocks ?? []).filter((b) => b.kind === "quiz" || b.kind === "tiebreak");
    return {
      title: t.t("Quiz questions"),
      hint: t.t("The team answers the quiz questions in What the team sees, then continues by the first route below. The questions score when the team finishes, as on a quiz walk."),
      count: questions.length,
      summary: questions.length ? (
        <>
          {questions.map((b) => (
            <SumRow key={b.id} label={b.kind === "tiebreak" ? t.t("Tie-breaker") : t.t("Question")}>
              {clip(b.text) || <SumNone>{t.t("empty")}</SumNone>}
            </SumRow>
          ))}
        </>
      ) : (
        <SumNone>{t.t("None yet — add a quiz question under What the team sees")}</SumNone>
      ),
    };
  },
};

/** The answer kind's part for this puzzle; the answer bar when it has none. */
function howOf(ctx: AnswerCtx): HowPart {
  const answer = ctx.cfg.answer;
  if (!answer) return barPart(ctx);
  // The table is keyed by kind, so each entry gets its own kind of answer.
  return (ANSWER_KIND_PARTS[answer.kind] as (a: Answer, ctx: AnswerCtx) => HowPart)(answer, ctx);
}

/** How the team answers: the kind, chosen at the top of the part, and that kind's own settings below it. */
export function answerPart(ctx: AnswerCtx): Part {
  const { cfg, onChange, t } = ctx;
  const how = howOf(ctx);
  return {
    id: "answer",
    ...how,
    summary: cfg.quiet ? (
      <>
        {how.summary}
        <SumRow label={t.t("After an answer")}>{t.t("Just move on")}</SumRow>
      </>
    ) : (
      how.summary
    ),
    editor: (
      <>
        <Field label={t.t("How the team answers")}>
          <select
            className="field__input"
            value={cfg.answer?.kind ?? ""}
            onChange={(e) => onChange(withAnswerKind(cfg, (e.target.value || undefined) as AnswerKind | undefined))}
          >
            {ANSWER_KINDS.map((k) => (
              <option key={k ?? ""} value={k ?? ""}>
                {t.t(ANSWER_KIND_LABEL[k ?? ""])}
              </option>
            ))}
          </select>
        </Field>
        {how.form}
        {usesMatchers(cfg) && !cfg.unanimous && (
          <Field label={t.t("After an answer")}>
            <select className="field__input" value={cfg.quiet ? "quiet" : ""} onChange={(e) => onChange(withOptional({ ...cfg }, "quiet", e.target.value === "quiet" || undefined))}>
              <option value="">{t.t("Show right or wrong")}</option>
              <option value="quiet">{t.t("Just move on")}</option>
            </select>
            {cfg.quiet && (
              <p className="field__hint">
                {t.t("Any answer is saved and the team goes on: a right one by its route, a wrong one by the first route below, for no points. The phone says neither; the results show which were right.")}
              </p>
            )}
          </Field>
        )}
      </>
    ),
  };
}

// --- the answer kinds' forms -------------------------------------------------

/** A two-key launch: how many keys, how close together, and where. */
function KeysForm({ graph, keys, onChange }: { graph: Graph; keys: AnswerOf<"keys">; onChange: (a: AnswerOf<"keys">) => void }) {
  const t = useT();
  const posts = keys.posts ?? [];
  const postRoles = keys.post_roles ?? [];
  const roles = (graph.roles ?? []).filter((r) => !r.secret);
  // Posts and their roles go together: a role stays with its post as
  // others come and go, and no trailing empty roles are kept.
  const setPosts = (nextPosts: string[], nextRoles: string[]) => {
    const trimmed = nextRoles.slice(0, nextPosts.length);
    while (trimmed.length && !trimmed[trimmed.length - 1]) trimmed.pop();
    onChange(withOptional(withOptional({ ...keys }, "posts", nextPosts.length ? nextPosts : undefined), "post_roles", trimmed.length ? trimmed : undefined));
  };
  return (
    <>
      <div className="box__row box__row--wrap">
        <NumberField label={t.t("Keys (empty: every player)")} value={keys.keys} onChange={(n) => onChange(withOptional({ ...keys }, "keys", n && n > 0 ? n : undefined))} />
        <NumberField label={t.t("Within (s)")} value={keys.window} onChange={(n) => onChange(withOptional({ ...keys }, "window", n && n > 0 ? n : undefined))} />
      </div>
      <Field label={t.t("Posts: turn each key at its own place (optional)")}>
        <div className="cond__days">
          {(graph.zones ?? []).length === 0 && <span className="field__hint">{t.t("— no zones yet —")}</span>}
          {(graph.zones ?? []).filter((z) => !z.group).map((z) => {
            const on = posts.includes(z.slug);
            return (
              <label key={z.slug} className="chip">
                <input
                  type="checkbox"
                  checked={on}
                  onChange={() => {
                    if (on) {
                      const i = posts.indexOf(z.slug);
                      setPosts(posts.filter((x) => x !== z.slug), postRoles.filter((_, j) => j !== i));
                    } else {
                      setPosts([...posts, z.slug], postRoles);
                    }
                  }}
                />
                {z.name || z.slug}
              </label>
            );
          })}
        </div>
      </Field>
      {posts.length > 0 && roles.length > 0 && (
        <Field label={t.t("Who turns the key at each post (optional)")}>
          {posts.map((slug, i) => (
            <label key={slug} className="box__row">
              <span className="field__hint">{zoneName(graph, slug)}</span>
              <select
                className="field__input"
                value={postRoles[i] ?? ""}
                onChange={(e) => {
                  const next = posts.map((_, j) => (j === i ? e.target.value : (postRoles[j] ?? "")));
                  setPosts(posts, next);
                }}
              >
                <option value="">{t.t("Anyone")}</option>
                {roles.map((r) => (
                  <option key={r.slug} value={r.slug}>
                    {r.name || r.slug}
                  </option>
                ))}
              </select>
            </label>
          ))}
        </Field>
      )}
    </>
  );
}

/** Item slots: what each is called, the item it wants, and whether the team keeps them. */
function ItemsForm({ graph, slots, onChange }: { graph: Graph; slots: AnswerOf<"items">; onChange: (a: AnswerOf<"items">) => void }) {
  const t = useT();
  const items = graph.items ?? [];
  const setSlot = (i: number, sl: ItemSlot) => onChange({ ...slots, slots: slots.slots.map((x, j) => (j === i ? sl : x)) });
  return (
    <>
      {items.length === 0 && <p className="field__hint">{t.t("This adventure has no items yet. Add them in Adventure settings, and give them to the team with a Give an item step.")}</p>}
      <Field label={t.t("Slots")} hint={t.t("In order: the team must put each slot's item in that slot.")}>
        {slots.slots.map((sl, i) => (
          <div key={i} className="box">
            <div className="box__row">
              <input
                className="field__input"
                value={sl.label ?? ""}
                placeholder={t.t("Slot {{n}}", { n: i + 1 })}
                aria-label={t.t("What the slot is called")}
                onChange={(e) => setSlot(i, withOptional({ ...sl }, "label", e.target.value || undefined))}
              />
              <Button variant="ghost" size="icon" className="danger" disabled={slots.slots.length <= 1} onClick={() => onChange({ ...slots, slots: slots.slots.filter((_, j) => j !== i) })} aria-label={t.t("Remove")}>
                <X size={ICON.sm} />
              </Button>
            </div>
            <ResourceSelect label={t.t("Wants")} value={sl.item} options={items} onChange={(item) => setSlot(i, { ...sl, item })} />
          </div>
        ))}
        {slots.slots.length < MAX_SLOTS && (
          <button type="button" className="add-btn" onClick={() => onChange({ ...slots, slots: [...slots.slots, { item: "" }] })}>
            <Plus size={ICON.sm} aria-hidden="true" />
            {t.t("Add slot")}
          </button>
        )}
      </Field>
      <Field label={t.t("Tell a team without the items")} hint={t.t("Naming them gives part of the answer away. For a way out, add a route that fires when the team is not carrying the items.")}>
        <select className="field__input" value={slots.missing ?? ""} onChange={(e) => onChange(withOptional({ ...slots }, "missing", (e.target.value || undefined) as MissingHint | undefined))}>
          {(["", "name", "none"] as const).map((k) => (
            <option key={k} value={k}>
              {t.t(MISSING_LABEL[k])}
            </option>
          ))}
        </select>
      </Field>
      <label className="check">
        <input type="checkbox" checked={!slots.keep} onChange={(e) => onChange(withOptional({ ...slots }, "keep", e.target.checked ? undefined : true))} />
        <span>
          {t.t("Use the items up")}
          <span className="field__hint check__hint">{t.t("They leave the backpack once the slots are filled right. Off, the team keeps them — for a badge it only has to show.")}</span>
        </span>
      </label>
    </>
  );
}

/**
 * A combination lock: how many wheels, the symbols they turn through, and
 * the right combination — written as the first route's answer, which is
 * all the lock is: a way of typing it.
 */
function LockForm({ cfg, lock, onChange }: { cfg: PuzzleConfig; lock: AnswerOf<"lock">; onChange: (c: PuzzleConfig) => void }) {
  const t = useT();
  const outputs = cfg.outputs ?? [];
  const first = outputs.findIndex((o) => o.trigger === "answer");
  const combo = (first >= 0 ? outputs[first]!.matchers?.[0]?.value ?? "" : "").split("|");
  const setLock = (l: AnswerOf<"lock">, nextCombo = combo) => {
    const value = Array.from({ length: l.wheels }, (_, i) => nextCombo[i] ?? l.symbols[0]?.value ?? "").join("|");
    onChange({
      ...cfg,
      answer: l,
      outputs: outputs.map((o, i) => (i === first ? { ...o, matchers: [{ kind: "exact", value }] } : o)),
    });
  };
  const setSymbol = (i: number, s: LockSymbol) => {
    const old = lock.symbols[i]!.value;
    setLock({ ...lock, symbols: lock.symbols.map((x, j) => (j === i ? s : x)) }, combo.map((c) => (c === old ? s.value : c)));
  };

  return (
    <>
      <div className="box__row">
        <NumberField label={t.t("Wheels")} value={lock.wheels} onChange={(n) => setLock({ ...lock, wheels: Math.min(6, Math.max(1, Math.round(n ?? 1))) })} />
      </div>
      <Field label={t.t("Symbols")} hint={t.t("Words, or pictures — each wheel shows the same ones, in this order.")}>
        {lock.symbols.map((s, i) => (
          <div key={i} className="box">
            <div className="box__row">
              <input className="field__input" value={s.label ?? s.value} aria-label={t.t("Symbol")}
                onChange={(e) => setSymbol(i, { ...s, label: e.target.value })} />
              <Button variant="ghost" size="icon" className="danger" disabled={lock.symbols.length <= 2}
                onClick={() => setLock({ ...lock, symbols: lock.symbols.filter((_, j) => j !== i), start: (lock.start ?? []).map((x) => Math.min(x, lock.symbols.length - 2)) })}
                aria-label={t.t("Remove")}
             >
                <X size={ICON.sm} />
              </Button>
            </div>
            <MediaEditor single media={s.image ? [s.image] : undefined} onChange={(m) => setSymbol(i, m?.[0] ? { ...s, image: m[0] } : withOptional({ ...s }, "image", undefined))} />
          </div>
        ))}
        <button type="button" className="add-btn" onClick={() => {
          let v = String(lock.symbols.length + 1);
          for (let n = lock.symbols.length + 2; lock.symbols.some((x) => x.value === v); n++) v = String(n);
          setLock({ ...lock, symbols: [...lock.symbols, { value: v, label: v }] });
        }}>
          <Plus size={ICON.sm} aria-hidden="true" />
          {t.t("Add symbol")}
        </button>
      </Field>
      <Field label={t.t("The right combination")}>
        <div className="box__row">
          {Array.from({ length: lock.wheels }, (_, w) => (
            <select key={w} className="field__input" value={combo[w] ?? ""} aria-label={t.t("Wheel {{n}}", { n: w + 1 })}
              onChange={(e) => setLock(lock, Array.from({ length: lock.wheels }, (_, i) => (i === w ? e.target.value : combo[i] ?? "")))}>
              {lock.symbols.map((s) => (
                <option key={s.value} value={s.value}>{s.label || s.value}</option>
              ))}
            </select>
          ))}
        </div>
      </Field>
      <Field label={t.t("Where the wheels start")} hint={t.t("So the lock does not open at the right combination.")}>
        <div className="box__row">
          {Array.from({ length: lock.wheels }, (_, w) => (
            <select key={w} className="field__input" value={lock.start?.[w] ?? 0} aria-label={t.t("Wheel {{n}}", { n: w + 1 })}
              onChange={(e) => setLock({ ...lock, start: Array.from({ length: lock.wheels }, (_, i) => (i === w ? Number(e.target.value) : lock.start?.[i] ?? 0)) })}>
              {lock.symbols.map((s, i) => (
                <option key={i} value={i}>{s.label || s.value}</option>
              ))}
            </select>
          ))}
        </div>
      </Field>
    </>
  );
}

/**
 * Questions with options to tap. With a right answer on every question it
 * is a marked form, like an accusation; without, the option picked is the
 * answer the routes below match — "Route each option its own way" writes
 * those routes.
 */
function ChoicesForm({ cfg, choice: choices, onChange }: { cfg: PuzzleConfig; choice: AnswerOf<"choice">; onChange: (c: PuzzleConfig) => void }) {
  const t = useT();
  const graded = isGraded(choices);
  const setFields = (fields: ChoiceField[]) => onChange({ ...cfg, answer: { kind: "choice", fields } });
  const setField = (i: number, f: ChoiceField) => setFields(choices.fields.map((x, j) => (j === i ? f : x)));

  return (
    <>
      {choices.fields.map((f, i) => (
        <div key={i} className="box">
          <div className="box__row">
            <input className="field__input" value={f.label ?? ""} placeholder={t.t("Question (optional for one)")} aria-label={t.t("Question")}
              onChange={(e) => setField(i, e.target.value ? { ...f, label: e.target.value } : withOptional({ ...f }, "label", undefined))} />
            <Button variant="ghost" size="icon" className="danger" disabled={choices.fields.length <= 1} onClick={() => setFields(choices.fields.filter((_, j) => j !== i))} aria-label={t.t("Remove")} title={t.t("Remove")}>
              <Trash2 size={ICON.sm} />
            </Button>
          </div>
          {f.options.map((o, k) => (
            <div key={k} className="box__row">
              {graded && (
                <input type="radio" name={`answer-${i}`} checked={f.answer === o.value} onChange={() => setField(i, { ...f, answer: o.value })} aria-label={t.t("Right answer")} title={t.t("Right answer")} />
              )}
              <input className="field__input" value={o.label ?? o.value} aria-label={t.t("Option")}
                onChange={(e) => setField(i, { ...f, options: f.options.map((x, j) => (j === k ? { ...x, label: e.target.value } : x)) })} />
              <Button variant="ghost" size="icon" className="danger" disabled={f.options.length <= 2}
                onClick={() => setField(i, withOptional({ ...f, options: f.options.filter((_, j) => j !== k) }, "answer", f.answer === o.value ? undefined : f.answer))}
                aria-label={t.t("Remove")}
             >
                <X size={ICON.sm} />
              </Button>
            </div>
          ))}
          <button type="button" className="add-btn" onClick={(e) => {
            const label = t.t("Option {{n}}", { n: f.options.length + 1 });
            setField(i, { ...f, options: [...f.options, { value: optionValue(label, f.options), label }] });
            focusAdded(e.currentTarget.parentElement, ":scope > .box__row");
          }}>
            <Plus size={ICON.sm} aria-hidden="true" />
            {t.t("Add option")}
          </button>
        </div>
      ))}
      <div className="box__row box__row--wrap">
        <button type="button" className="add-btn" onClick={() => setFields([...choices.fields, { label: "", options: [{ value: "a", label: "A" }, { value: "b", label: "B" }], ...(graded ? { answer: "a" } : {}) }])}>
          <Plus size={ICON.sm} aria-hidden="true" />
          {t.t("Add question")}
        </button>
        <label className="check">
          <input type="checkbox" checked={graded} onChange={(e) =>
            setFields(choices.fields.map((f) => (e.target.checked ? { ...f, answer: f.answer || f.options[0]!.value } : withOptional({ ...f }, "answer", undefined))))} />
          {t.t("Mark it: every question has a right answer")}
        </label>
        {!graded && choices.fields.length === 1 && (
          <Button variant="link" onClick={() => onChange({
            ...cfg,
            outputs: [
              ...choices.fields[0]!.options.map((o): Output => ({ port: o.value, label: o.label || o.value, trigger: "answer", matchers: [{ kind: "exact", value: o.value }] })),
              ...(cfg.outputs ?? []).filter((o) => o.trigger !== "answer"),
            ],
          })}>
            {t.t("Route each option its own way")}
          </Button>
        )}
      </div>
    </>
  );
}

/** A printable QR code of each exact accepted answer, drawn from the saved draft. */
function AnswerQRs({ node, cfg }: { node: string; cfg: PuzzleConfig }) {
  const t = useT();
  const slug = useContext(AdventureSlug);
  const values = [...new Set((cfg.outputs ?? []).flatMap((o) => (o.matchers ?? []).filter((m) => m.kind === "exact" && m.value).map((m) => m.value!)))];
  if (!slug || values.length === 0) return null;
  return (
    <Field label={t.t("QR codes to print")} hint={t.t("Opens a page to print with the code of an accepted answer, labelled with the step and the adventure but not the answer. A new answer shows once the adventure is saved.")}>
      <div className="box__row box__row--wrap">
        {values.map((v) => (
          <a key={v} className="btn link" href={`/api/admin/adventures/${encodeURIComponent(slug)}/graph/qr?${new URLSearchParams({ node, value: v, sheet: "1" })}`} target="_blank" rel="noreferrer">
            {t.t("Print QR: {{answer}}", { answer: v })}
          </a>
        ))}
      </div>
    </Field>
  );
}

/**
 * The answer bar of a typed or scanned answer: its words, and for typing
 * the keyboard. Empty fields are the phone's own.
 */
function BarForm({ cfg, onChange, scan, search }: { cfg: PuzzleConfig; onChange: (c: PuzzleConfig) => void; scan?: boolean; search?: boolean }) {
  const t = useT();
  const bar = cfg.bar ?? {};
  const set = (field: keyof AnswerBar, value: AnswerBar[keyof AnswerBar] | undefined) => {
    const next = withOptional({ ...bar }, field, value || undefined);
    onChange(withOptional({ ...cfg }, "bar", Object.keys(next).length ? next : undefined));
  };
  return (
    <>
      {search ? (
        <Field label={t.t("Outside the zones")} hint={t.t("What the phone says while the team stands in none of the zones, such as “You are outside the map. Go to the park.”")}>
          <input
            className="field__input"
            value={bar.placeholder ?? ""}
            placeholder={(cfg.answer?.kind === "search" && cfg.answer.group) ? t.t("You're outside the area.") : t.t("You're not there yet.")}
            onChange={(e) => set("placeholder", e.target.value)}
          />
        </Field>
      ) : (
        !scan && (
          <Field label={t.t("Placeholder")} hint={t.t("Greyed-out text in the empty box, such as “The ship's name”.")}>
            <input className="field__input" value={bar.placeholder ?? ""} placeholder={t.t("Your answer")} onChange={(e) => set("placeholder", e.target.value)} />
          </Field>
        )
      )}
      <Field label={t.t("Button")}>
        <input className="field__input" value={bar.button ?? ""} placeholder={scan ? t.t("Scan the code") : search ? t.t("We're here") : t.t("Answer")} onChange={(e) => set("button", e.target.value)} />
      </Field>
      {!scan && !search && (
        <Field label={t.t("Keyboard")}>
          <select className="field__input" value={bar.keyboard ?? ""} onChange={(e) => set("keyboard", e.target.value as AnswerBar["keyboard"])}>
            {(Object.keys(KEYBOARD_LABEL) as (keyof typeof KEYBOARD_LABEL)[]).map((k) => (
              <option key={k} value={k}>
                {t.t(KEYBOARD_LABEL[k])}
              </option>
            ))}
          </select>
        </Field>
      )}
    </>
  );
}

/**
 * A search: the team presses "We're here" and the route whose zone it
 * stands in is taken. The group decides which zones the phone names —
 * "You are in sector C3" — including cells with nothing to find.
 */
function SearchForm({ cfg, search, graph, onChange }: { cfg: PuzzleConfig; search: AnswerOf<"search">; graph: Graph; onChange: (c: PuzzleConfig) => void }) {
  const t = useT();
  const groups = zoneGroups(graph.zones ?? []);
  return (
    <>
      <Field label={t.t("Tell the team which of these it is in")} hint={groups.length ? undefined : t.t("Give zones a group under Adventure settings → Zones, such as the cells of a grid.")}>
        <select
          className="field__input"
          value={search.group ?? ""}
          onChange={(e) => onChange({ ...cfg, answer: withOptional({ ...search }, "group", e.target.value || undefined) })}
        >
          <option value="">{t.t("The zones of the routes below")}</option>
          {groups.map((g) => (
            <option key={g} value={g}>
              {g}
            </option>
          ))}
        </select>
      </Field>
      <Field label={t.t("Seconds spent searching")} hint={t.t("The phone searches this long, a bar filling, before it answers. Leave empty to answer at once.")}>
        <input
          className="field__input"
          type="number"
          min={0}
          max={60}
          value={search.search_seconds ?? ""}
          onChange={(e) => onChange({ ...cfg, answer: withOptional({ ...search }, "search_seconds", e.target.value === "" || e.target.value === "0" ? undefined : Number(e.target.value)) })}
        />
      </Field>
      <label className="check">
        <input type="checkbox" checked={!!cfg.repeatable} onChange={(e) => onChange(withOptional({ ...cfg }, "repeatable", e.target.checked || undefined))} />
        {t.t("Can be searched again on a later visit")}
      </label>
      <BarForm cfg={cfg} onChange={onChange} search />
    </>
  );
}

/** The colours a new card takes in turn. */
const CARD_COLOURS = ["#2f6f8f", "#8a5a2b", "#4f7a3a", "#7a3f74", "#b0413e", "#3d5a99", "#6b6b2f", "#2f7a6b"];

/**
 * An order puzzle's cards, in their right order: each a text on a colour,
 * a picture, or both. Adding, removing or moving a card deals them anew,
 * so the team never starts at the answer.
 */
function OrderForm({ order, onChange }: { order: AnswerOf<"order">; onChange: (a: AnswerOf<"order">) => void }) {
  const t = useT();
  const cards = order.cards;
  const setCard = (i: number, c: OrderCard) => onChange({ ...order, cards: cards.map((x, j) => (j === i ? c : x)) });
  const setCards = (next: OrderCard[]) => onChange({ ...order, cards: next, start: shuffledDeal(next.length) });
  const swap = (i: number, j: number) => setCards(cards.map((c, k) => (k === i ? cards[j]! : k === j ? cards[i]! : c)));
  const name = (c: OrderCard, i: number) => c.text || t.t("Card {{n}}", { n: i + 1 });
  return (
    <>
      <Field label={t.t("Cards, in the right order")} hint={t.t("Text on a colour, a picture behind it, or both. The team gets them shuffled.")}>
        {cards.map((c, i) => (
          <div key={i} className="box">
            <div className="box__row">
              <input
                type="color"
                className="look__swatch"
                aria-label={t.t("Colour")}
                value={c.color ?? "#ffffff"}
                onChange={(e) => setCard(i, { ...c, color: e.target.value.toLowerCase() })}
              />
              <input
                className="field__input"
                value={c.text ?? ""}
                placeholder={t.t("Card {{n}}", { n: i + 1 })}
                aria-label={t.t("Text on the card")}
                onChange={(e) => setCard(i, withOptional({ ...c }, "text", e.target.value || undefined))}
              />
              <Button variant="ghost" size="icon" disabled={i === 0} onClick={() => swap(i, i - 1)} aria-label={t.t("Move up")}>
                <ArrowUp size={ICON.sm} />
              </Button>
              <Button variant="ghost" size="icon" disabled={i === cards.length - 1} onClick={() => swap(i, i + 1)} aria-label={t.t("Move down")}>
                <ArrowDown size={ICON.sm} />
              </Button>
              <Button variant="ghost" size="icon" className="danger" disabled={cards.length <= MIN_CARDS} onClick={() => setCards(cards.filter((_, j) => j !== i))} aria-label={t.t("Remove")}>
                <X size={ICON.sm} />
              </Button>
            </div>
            <MediaEditor single media={c.image ? [c.image] : undefined} onChange={(m) => setCard(i, m?.[0] ? { ...c, image: m[0] } : withOptional({ ...c }, "image", undefined))} />
          </div>
        ))}
        {cards.length < MAX_CARDS && (
          <button
            type="button"
            className="add-btn"
            onClick={() => setCards([...cards, { text: "", color: CARD_COLOURS[cards.length % CARD_COLOURS.length]! }])}
          >
            <Plus size={ICON.sm} aria-hidden="true" />
            {t.t("Add card")}
          </button>
        )}
      </Field>
      <Field label={t.t("Dealt to the team as")}>
        <div className="box__row box__row--wrap">
          <span className="field__hint">{(order.start ?? cards.map((_, i) => cards.length - 1 - i)).map((k) => (cards[k] ? name(cards[k], k) : "?")).join(" · ")}</span>
          <Button variant="ghost" size="sm" onClick={() => onChange({ ...order, start: shuffledDeal(cards.length) })}>
            {t.t("Shuffle again")}
          </Button>
        </div>
      </Field>
    </>
  );
}

/**
 * A tile puzzle's picture and grid. The phone cuts the picture itself, so
 * one upload is all it takes; the grid decides how hard it is.
 */
function TilesForm({ tiles, onChange }: { tiles: AnswerOf<"tiles">; onChange: (t: AnswerOf<"tiles">) => void }) {
  const t = useT();
  const clamp = (n: number | undefined) => Math.min(8, Math.max(2, Math.round(n ?? 3)));
  return (
    <>
      <MediaEditor
        single
        media={tiles.image ? [tiles.image] : undefined}
        onChange={(m) => onChange(m?.[0] ? { ...tiles, image: m[0] } : withOptional({ ...tiles }, "image", undefined))}
      />
      <div className="box__row">
        <NumberField label={t.t("Rows")} value={tiles.rows} onChange={(n) => onChange({ ...tiles, rows: clamp(n) })} />
        <NumberField label={t.t("Columns")} value={tiles.cols} onChange={(n) => onChange({ ...tiles, cols: clamp(n) })} />
      </div>
      <p className="field__hint">{t.t("{{n}} pieces. 3 × 3 is quick; 4 × 5 takes a few minutes.", { n: tiles.rows * tiles.cols })}</p>
    </>
  );
}
