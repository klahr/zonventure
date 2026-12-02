import { useContext, useEffect, useState, type ReactNode } from "react";
import type {
  Branch,
  Edge,
  EffectConfig,
  Graph,
  HubConfig,
  Issue,
  Node,
  Policy,
  Case,
  SplitConfig,
  SwitchConfig,
  Item,
  WebhookMethod,
  Zone,
} from "@zonventure/graph";
import { MAX_PATHS, MIN_PATHS, WEBHOOK_METHODS, answerOptions, withBlocks, matcherLabel, nodeBySlug, portLabel, puzzlesInto, referAnswer, resolveAnswer } from "@zonventure/graph";
import { THEMES } from "@zonventure/play-ui";
import { contentT, useT } from "../i18n.tsx";
import { emails, siteName } from "@zonventure/api";
import { useSession } from "../session.tsx";
import { Dialog } from "../ui/dialogs.tsx";
import { EmailPreview } from "../ui/emailPreview.tsx";
import { ConditionEditor } from "./ConditionEditor.tsx";
import { MediaEditor } from "./MediaEditor.tsx";
import { OpenThemes } from "./ThemesModal.tsx";
import { BlocksEditor } from "./BlocksEditor.tsx";
import { EditingAs, Field, ZoneSelect, type StepEdit, type StepEditOpts } from "./fields.tsx";
import { AlertTriangle, Check, ChevronLeft, ChevronRight, Eye, Loader2, Plus, Trash2, X } from "lucide-react";
import { Button, HelpPopover, ICON } from "./dz/ui.tsx";
import { STEP, VISIBLE } from "./dz/types.tsx";
import { ConceptIcon, PART } from "./dz/concepts.tsx";
import { ZoneMap } from "./ZoneMap.tsx";
import { nearLastZone, renameZone, retitle, shownZoneName, zoneName } from "./zones.ts";
import { MarkdownArea } from "./MarkdownArea.tsx";
import { SimpleStep } from "./SimpleStep.tsx";
import { isNarrow } from "./device.ts";
import { NumberField, ResourceSelect, SumNone, SumRow, clip, withOptional, type Part, type T } from "./inspector/shared.tsx";
import { MatcherList, puzzleParts } from "./inspector/puzzleParts.tsx";

interface Props {
  node: Node;
  graph: Graph;
  issues: Issue[];
  onChange: (n: Node) => void;
  /** For edits that reach beyond this node, such as naming an answer a crossroads refers to. */
  onEdit: StepEdit;
  onDelete: () => void;
  /** Close the inspector (deselect). */
  onClose: () => void;
  /** Open this step in the phone preview. */
  onPreview: () => void;
  /** Viewing an old version: everything shows, nothing edits. */
  readOnly?: boolean;
  /** Under the settings, never read-only: the step's work and discussion. */
  after?: ReactNode;
  /** Where the draft's autosave stands, said here after an edit made here. */
  save?: "saving" | "saved" | "failed";
}

/**
 * The right-hand panel: every setting of the selected node.
 *
 * Every field writes straight through to the document; the undo history
 * coalesces consecutive edits to one node, so typing a prompt is one undo
 * step rather than one per keystroke.
 *
 * The settings come in parts (see partsOf). The overview shows each part
 * as a card: what the team reads, and a step's only setting, are edited
 * in the card; everything else shows a read-only digest with Edit, which
 * opens the part alone on a page of its own.
 */
export function Inspector({ node, graph, issues, onChange: change, onEdit: edit, onDelete, onClose, onPreview, readOnly, after, save }: Props) {
  const t = useT();
  // An edit made here is said to be saved here, beside it: the toolbar's
  // mark is far off, and only an icon on a laptop. "Saved" stays a moment.
  const [edited, setEdited] = useState(false);
  const onChange = (n: Node) => {
    setEdited(true);
    change(n);
  };
  const onEdit: StepEdit = (g, step, opts) => {
    setEdited(true);
    edit(g, step, opts);
  };
  const editingAs = useContext(EditingAs);
  useEffect(() => {
    if (!edited || save !== "saved") return;
    const id = setTimeout(() => setEdited(false), 2000);
    return () => clearTimeout(id);
  }, [edited, save]);
  const kind = STEP[node.type];
  const Icon = kind.icon;
  const [open, setOpen] = useState<string | null>(null);
  // On a phone a puzzle or story opens on its simple form; More options
  // shows every setting, for this step until another is selected.
  const [fullFor, setFullFor] = useState<string | null>(null);
  const simple = !readOnly && isNarrow() && (node.type === "puzzle" || node.type === "story") && fullFor !== node.slug;
  const parts = partsOf(node, graph, onChange, onEdit, t, setOpen, editingAs);
  const page = parts.find((p) => p.id === open);
  // Issues about a route, branch or path belong to the part listing them.
  const portIssues = issues.filter((i) => i.port).length;

  return (
    <>
      {/* dazyflow's inspector head: the step's icon, its name edited in
          place as the title, what the step type does, and close. */}
      <div className="panel-head inspector-head">
        <span className="inspector-identity">
          <span className={`inspector-drop-icon dz-step-icon dz-step-icon--${node.type}`} aria-hidden="true">
            <Icon size={ICON.lg} />
          </span>
          <span className="inspector-identity-text">
            <input
              className="inspector-name"
              value={node.title ?? ""}
              placeholder={t.t(kind.label)}
              spellCheck={false}
              disabled={readOnly}
              onChange={(e) => {
                const title = e.target.value;
                // A suggestion is the step alone: its zone keeps its name.
                const g = editingAs.suggesting ? graph : retitle(graph, node, title, [t.t("Puzzle"), t.t("Story"), t.t("Start"), t.t("Place")], editingAs.translating);
                onEdit(g, (n) => ({ ...n, title }));
              }}
              aria-label={t.t("Title")}
            />
            <span className="inspector-subtitle">{t.t(kind.label)}</span>
          </span>
          <HelpPopover label={t.t("What this step does")} body={t.t(kind.about)} />
        </span>
        <span className="inspector-head-right">
          <span className="inspector-save" role="status">
            {edited && save === "saving" && (
              <span className="editor-saving">
                <Loader2 size={ICON.sm} className="spin" />
                {t.t("Saving…")}
              </span>
            )}
            {edited && save === "saved" && (
              <span className="editor-saved">
                <Check size={ICON.sm} />
                {t.t("Saved")}
              </span>
            )}
            {save === "failed" && (
              <span className="editor-unsaved">
                <AlertTriangle size={ICON.sm} />
                {t.t("Not saved")}
              </span>
            )}
          </span>
          {VISIBLE.has(node.type) && (
            <Button variant="ghost" size="icon" onClick={onPreview} aria-label={t.t("Preview this step")} title={t.t("Preview this step")}>
              <Eye size={ICON.md} />
            </Button>
          )}
          <Button variant="ghost" size="icon" className="inspector-close" onClick={onClose} aria-label={t.t("Close inspector")} title={t.t("Close inspector")}>
            <X size={ICON.md} />
          </Button>
        </span>
      </div>
      {page && (
        <div className="ipage__bar">
          <Button variant="ghost" size="sm" onClick={() => setOpen(null)} aria-label={t.t("Back to all settings")}>
            <ChevronLeft size={ICON.sm} />
            {t.t("All settings")}
          </Button>
          <span className="ipage__title">
            {PART[page.id] && <ConceptIcon {...PART[page.id]!} />}
            {page.title}
          </span>
        </div>
      )}
    <div className={"inspector-body" + (page && PART[page.id] ? ` concept--${PART[page.id]!.concept}` : "")} key={page?.id ?? ""}>
    <div className="insp inspector-edits" {...(readOnly ? { inert: true } : {})}>

      {!simple && !page && fullFor === node.slug && isNarrow() && (
        <Button variant="ghost" size="sm" className="insp__simple" onClick={() => setFullFor(null)}>
          <ChevronLeft size={ICON.sm} />
          {t.t("Back to the simple view")}
        </Button>
      )}
      {issues.length > 0 && !page && (
        <ul className="insp__issues">
          {issues.map((i, k) => (
            <li key={k} className={`issue issue--${i.severity}`}>
              {i.port ? <strong>{portLabel(node, i.port, graph.roles)}: </strong> : null}
              {t.t(i.message)}
            </li>
          ))}
        </ul>
      )}

      {simple ? (
        <SimpleStep node={node} graph={graph} onChange={onChange} onEdit={onEdit} onDelete={onDelete} onMore={() => setFullFor(node.slug)} />
      ) : page ? (
        <>
          {page.hint && <p className="field__hint ipage__hint">{page.hint}</p>}
          <div className="ipage__body">{page.editor}</div>
        </>
      ) : (
        parts.map((p) => <PartCard key={p.id} part={p} issues={p.ports ? portIssues : 0} readOnly={!!readOnly} onOpen={() => setOpen(p.id)} />)
      )}

      {!readOnly && !page && !simple && (
        <div className="inspector-actions">
          {(node.type !== "start" || graph.nodes.filter((n) => n.type === "start").length > 1) && (
            <Button variant="danger" onClick={onDelete}>
              <Trash2 size={ICON.sm} />
              {t.t("Delete step")}
            </Button>
          )}
        </div>
      )}
    </div>
    {!page && after}
    </div>
    </>
  );
}

function PartCard({ part, issues, readOnly, onOpen }: { part: Part; issues: number; readOnly: boolean; onOpen: () => void }) {
  const t = useT();
  const drill = part.summary !== undefined;
  const concept = PART[part.id];
  return (
    <section className={"ipart" + (concept ? ` concept--${concept.concept}` : "")}>
      <header className="ipart__head">
        <h3 className="ipart__title">
          {concept && <ConceptIcon {...concept} />}
          {part.title}
          {part.count !== undefined && <span className="ipart__count">{part.count}</span>}
        </h3>
        {issues > 0 && (
          <span className="ipart__issues" title={t.t("{{n}} problems here", { n: issues })}>
            <AlertTriangle size={ICON.xs} aria-hidden="true" />
            {issues}
          </span>
        )}
        {drill && <ChevronRight className="ipart__chevron" size={ICON.md} aria-hidden="true" />}
      </header>
      {drill ? (
        // The whole card opens the part: the digest's button is stretched
        // over it (see .ipart__summary::after), the chevron says so.
        <button
          type="button"
          className="ipart__summary"
          onClick={onOpen}
          aria-label={readOnly ? t.t("View {{part}}", { part: part.title }) : t.t("Edit {{part}}", { part: part.title })}
        >
          {part.summary}
        </button>
      ) : (
        <div className="ipart__body">{part.editor}</div>
      )}
    </section>
  );
}

/** The parts of a node's settings, in the order the inspector shows them. */
function partsOf(node: Node, graph: Graph, onChange: (n: Node) => void, onEdit: StepEdit, t: T, openPart: (id: string) => void, editingAs: EditingAs): Part[] {
  // An edit beside the step: the step itself stays as it is.
  const onGraphChange = (g: Graph, opts?: StepEditOpts) => onEdit(g, (n) => n, opts);
  // A hub's wire from Done, which a home screen or a one-way choice takes
  // away: not something a suggestion, the step alone, can do.
  const doneWire = (e: Edge) => e.from === node.slug && e.from_port === "done";
  const parts: Part[] = [];
  switch (node.type) {
    case "start":
      parts.push({ id: "place", title: t.t("Where teams start"), editor: <StartForm node={node} graph={graph} onEdit={onEdit} /> });
      break;
    case "puzzle":
      if (node.puzzle) parts.push(...puzzleParts(node, node.puzzle, graph, (puzzle) => onChange({ ...node, puzzle }), onEdit, t, openPart));
      break;
    case "story": {
      const story = node.story ?? {};
      parts.push({
        id: "content",
        title: t.t("What the team sees"),
        editor: (
          <>
            <BlocksEditor node={node} graph={graph} blocks={story.blocks} textLabel={t.t("Text")} onChange={(blocks) => onChange(withBlocks(node, blocks))} onEdit={onEdit} />
          </>
        ),
      });
      parts.push({
        id: "rules",
        title: t.t("Rules"),
        summary: (
          <>
            <SumRow label={t.t("Continue")}>{story.zone ? t.t("inside {{zone}}", { zone: zoneName(graph, story.zone) }) : t.t("anywhere")}</SumRow>
            <SumRow label={t.t("Shown")}>{story.once ? t.t("only the first time") : t.t("every time")}</SumRow>
          </>
        ),
        editor: (
          <>
            <ZoneSelect
              graph={graph}
              label={t.t("Only continue inside a zone")}
              value={story.zone}
              onChange={(zone) => onChange({ ...node, story: withOptional({ ...story }, "zone", zone) })}
              here={{
                name: node.title || t.t("Story"),
                set: (zones, slug) => onEdit({ ...graph, zones }, (n) => ({ ...n, story: { ...n.story, zone: slug } })),
              }}
            />
            <label className="check">
              <input type="checkbox" checked={!!story.once} onChange={(e) => onChange({ ...node, story: withOptional({ ...story }, "once", e.target.checked || undefined) })} />
              <span>
                {t.t("Show only the first time")}
                <span className="field__hint check__hint">{t.t("A team that comes this way again passes straight through — for an arrival or introduction on a branch it returns to.")}</span>
              </span>
            </label>
          </>
        ),
      });
      break;
    }
    case "hub":
      if (node.hub)
        parts.push(
          ...hubParts(node.hub, graph, (hub) => onChange({ ...node, hub }), editingAs.suggesting && graph.edges.some(doneWire) ? undefined : (kind) => {
            // A home screen and a one-way choice have no done output; drop a
            // wire from it with it.
            const leaves = kind === "back";
            onEdit(!leaves && graph.edges.some(doneWire) ? { ...graph, edges: graph.edges.filter((e) => !doneWire(e)) } : graph, (n) => ({
              ...n,
              hub: withOptional(
                withOptional(withOptional({ ...n.hub! }, "required", leaves ? n.hub!.required : undefined), "home", kind === "home" || undefined),
                "one_way",
                kind === "one_way" || undefined,
              ),
            }));
          }, t),
        );
      break;
    case "gate":
      if (node.gate)
        parts.push({
          id: "condition",
          title: t.t("Pass when"),
          editor: (
            <>
              <p className="field__hint">{t.t("Otherwise the team takes the fail route.")}</p>
              <ConditionEditor graph={graph} value={node.gate.condition} onChange={(condition) => onChange({ ...node, gate: { condition } })} />
            </>
          ),
        });
      break;
    case "switch":
      parts.push(...switchParts(node, graph, onEdit, t));
      break;
    case "split":
      parts.push(...splitParts(node, onChange, graph, t));
      break;
    case "join":
      parts.push({
        id: "join",
        title: t.t("Meets"),
        hint: t.t("Wire every path of one split here. Each group waits on this step until the last arrives; then the team goes on together, with every item, note and point each group found."),
        summary: <SumRow label={t.t("Goes on")}>{t.t("once every group is here")}</SumRow>,
        editor: (
          <p className="field__hint">
            {t.t("Wire every path of one split here. Each group waits on this step until the last arrives; then the team goes on together, with every item, note and point each group found.")}
          </p>
        ),
      });
      break;
    case "effect":
      if (node.effect) parts.push({ id: "effect", title: t.t("Does"), editor: <EffectForm cfg={node.effect} graph={graph} onChange={(effect) => onChange({ ...node, effect })} onNewItem={editingAs.suggesting ? undefined : (item) => onEdit({ ...graph, items: [...(graph.items ?? []), item] }, (n) => ({ ...n, effect: { ...n.effect!, item: item.slug } }))} onGraphChange={onGraphChange} /> });
      break;
    case "end": {
      const end = node.end ?? {};
      parts.push({
        id: "content",
        title: t.t("How it ends"),
        editor: (
          <>
            <Field label={t.t("Outcome")}>
              <select className="field__input" value={end.outcome ?? ""} onChange={(e) => onChange({ ...node, end: { ...end, outcome: e.target.value as "complete" | "fail" } })}>
                {!end.outcome && <option value="" disabled>{t.t("Choose: success or failure")}</option>}
                <option value="complete">{t.t("Success")}</option>
                <option value="fail">{t.t("Failure")}</option>
              </select>
            </Field>
            <BlocksEditor node={node} graph={graph} blocks={end.blocks} textLabel={t.t("Closing text")} onChange={(blocks) => onChange(withBlocks({ ...node, end }, blocks))} onEdit={onEdit} />
          </>
        ),
      });
      break;
    }
  }
  if (VISIBLE.has(node.type)) {
    const titles = (node.unlocks ?? []).map((s) => (graph.journal ?? []).find((e) => e.slug === s)?.title || s);
    parts.push({
      id: "journal",
      title: t.t("Notes for the journal"),
      count: titles.length || undefined,
      summary: titles.length ? <span className="isum__chips">{titles.map((x) => <span key={x} className="chip concept--journal">{x}</span>)}</span> : <SumNone>{t.t("None")}</SumNone>,
      editor: <UnlocksField graph={graph} value={node.unlocks} onChange={(unlocks) => onChange(withOptional({ ...node }, "unlocks", unlocks.length ? unlocks : undefined))} />,
    });
  }
  return parts;
}

// --- start -----------------------------------------------------------------

/**
 * Where a start is. With one start and no place, teams begin wherever they
 * are; give a start a place, or add a second start, and each team picks
 * one and must stand in its zone to begin.
 */
function StartForm({ node, graph, onEdit }: { node: Node; graph: Graph; onEdit: StepEdit }) {
  const t = useT();
  const { suggesting, translating } = useContext(EditingAs);
  const zones = graph.zones ?? [];
  const slug = node.start?.zone;
  const zone = zones.find((z) => z.slug === slug);
  const starts = graph.nodes.filter((n) => n.type === "start").length;

  const setZone = (g: Graph, z: string | undefined) =>
    onEdit(g, (n) => withOptional({ ...n }, "start", z ? { zone: z } : undefined));
  const editZone = (next: Zone) => onEdit({ ...graph, zones: zones.map((z) => (z.slug === next.slug ? next : z)) }, (n) => n);
  const newPlace = () => {
    const used = new Set(zones.map((z) => z.slug));
    let i = 1;
    while (used.has(`start-${i}`)) i++;
    const z: Zone = { slug: `start-${i}`, name: node.title || t.t("Start"), ...nearLastZone(zones), radius_m: 30 };
    setZone({ ...graph, zones: [...zones, z] }, z.slug);
  };

  return (
    <>
      <Field
        label={t.t("Where teams start")}
        hint={
          starts > 1
            ? t.t("This adventure has several starts. Each team picks one, and begins once it stands there.")
            : zone
              ? t.t("Teams begin once they stand here.")
              : t.t("Anywhere: teams begin as soon as the event starts.")
        }
      >
        <select className="field__input" value={slug ?? ""} onChange={(e) => setZone(graph, e.target.value || undefined)}>
          <option value="">{t.t("Anywhere")}</option>
          {zones.map((z) => (
            <option key={z.slug} value={z.slug}>
              {z.name || z.slug}
            </option>
          ))}
        </select>
      </Field>
      {!zone && (
        <button type="button" className="add-btn" disabled={suggesting} title={suggesting ? t.t("Places are made and moved outside a suggestion.") : undefined} onClick={newPlace}>
          <Plus size={ICON.sm} aria-hidden="true" />
          {t.t("Pick a place on the map")}
        </button>
      )}
      {zone && (
        <>
          {/* A suggestion is the step alone: the place is renamed and moved outside one. */}
          <Field label={t.t("Name of the place")} hint={suggesting ? t.t("Places are made and moved outside a suggestion.") : t.t("Teams see this when they choose where to start.")}>
            <input className="field__input" value={shownZoneName(zone, translating)} placeholder={zone.slug} disabled={suggesting} onChange={(e) => onEdit(renameZone(graph, zone, e.target.value, translating), (n) => n, { main: true })} />
          </Field>
          {!suggesting && <ZoneMap key={zone.slug} zone={zone} onChange={editZone} />}
        </>
      )}
    </>
  );
}

// --- hub -------------------------------------------------------------------

const POLICIES: { p: Policy; label: string; hint: string }[] = [
  { p: "choice", label: "Team chooses", hint: "The team picks which branch to do next." },
  { p: "sequence", label: "In order", hint: "Branches in the order listed." },
  { p: "shuffle", label: "Shuffled per team", hint: "Each team gets its own order, so they don't all go to the same place first." },
  { p: "spread", label: "Least busy", hint: "Send each team to the branch with the fewest teams in it." },
  { p: "capacity", label: "Capacity limits", hint: "Respect a maximum number of teams per branch." },
  { p: "random", label: "Random", hint: "Random, but reproducible for each team." },
];

/** What a team does after a hub's branch: come back to it, carry on (one way), or keep coming back (home screen). */
type HubKind = "back" | "one_way" | "home";
const HUB_KINDS: { k: HubKind; label: string; hint: string }[] = [
  { k: "back", label: "Come back here when done", hint: "Each branch leads back here. Teams move on once enough branches are done." },
  { k: "one_way", label: "One way: pick one and carry on", hint: "Teams pick one branch and carry on down it. They never come back here, so there is no way on from this step itself." },
  {
    k: "home",
    label: "Home screen",
    hint: "Teams keep coming back here. Branches stay open after a visit, teams can go back here from anywhere inside them, and it never finishes — end the adventure from one of its branches.",
  },
];

function hubParts(cfg: HubConfig, graph: Graph, onChange: (c: HubConfig) => void, onKind: ((kind: HubKind) => void) | undefined, t: T): Part[] {
  const branches = cfg.branches ?? [];
  const policy = POLICIES.find((p) => p.p === cfg.policy);
  const setBranch = (i: number, b: Branch) => onChange({ ...cfg, branches: branches.map((x, j) => (j === i ? b : x)) });
  const parts: Part[] = [
    {
      id: "setup",
      title: t.t("How branches are picked"),
      summary: (
        <>
          <SumRow label={t.t("Picked")}>{policy ? t.t(policy.label) : cfg.policy}</SumRow>
          {cfg.home ? (
            <SumRow label={t.t("Home screen")}>{t.t("yes — teams keep coming back")}</SumRow>
          ) : cfg.one_way ? (
            <SumRow label={t.t("One way")}>{t.t("yes — teams pick one and carry on")}</SumRow>
          ) : (
            <SumRow label={t.t("Moves on after")}>{cfg.required ? t.t("{{n}} of {{total}} branches", { n: cfg.required, total: branches.length }) : t.t("all branches")}</SumRow>
          )}
          {cfg.policy === "choice" && cfg.hide_locked && <SumRow label={t.t("Closed branches")}>{t.t("hidden")}</SumRow>}
        </>
      ),
      editor: (
        <>
          <Field label={t.t("How branches are picked")} hint={policy ? t.t(policy.hint) : undefined}>
            <select className="field__input" value={cfg.policy} onChange={(e) => onChange({ ...cfg, policy: e.target.value as Policy })}>
              {POLICIES.map((p) => (
                <option key={p.p} value={p.p}>
                  {t.t(p.label)}
                </option>
              ))}
            </select>
          </Field>
          {cfg.policy === "choice" && (
            <fieldset className="field">
              <legend className="field__label">{t.t("After a branch")}</legend>
              {HUB_KINDS.map(({ k, label, hint }) => (
                <label key={k} className="check">
                  <input
                    type="radio"
                    name={`hub-kind-${cfg.branches?.map((b) => b.port).join("-") ?? ""}`}
                    checked={(cfg.home ? "home" : cfg.one_way ? "one_way" : "back") === k}
                    disabled={!onKind}
                    onChange={() => onKind?.(k)}
                  />
                  <span>
                    {t.t(label)}
                    <span className="field__hint check__hint">{t.t(hint)}</span>
                  </span>
                </label>
              ))}
              {!onKind && <span className="field__hint check__hint">{t.t("Switched on outside a suggestion: it takes away the step's wire onward.")}</span>}
            </fieldset>
          )}
          {!cfg.home && !cfg.one_way && (
            <Field label={t.t("Branches required before moving on")} hint={t.t("Leave empty for all of them.")}>
              <input
                className="field__input"
                type="number"
                min={0}
                max={branches.length}
                value={cfg.required ?? ""}
                onChange={(e) => onChange(withOptional({ ...cfg }, "required", e.target.value === "" ? undefined : Number(e.target.value)))}
              />
            </Field>
          )}
          {cfg.policy === "choice" && (
            <label className="check">
              <input type="checkbox" checked={!!cfg.hide_locked} onChange={(e) => onChange(withOptional({ ...cfg }, "hide_locked", e.target.checked || undefined))} />
              {t.t("Hide branches that are not open yet")}
            </label>
          )}
        </>
      ),
    },
  ];
  if (cfg.policy === "choice")
    parts.push({
      id: "text",
      title: t.t("What the team sees"),
      editor: (
        <Field label={t.t("Text")} hint={t.t("Shown above the branches. Markdown. Empty says “Choose where to go next.”")}>
          <MarkdownArea className="field__input" rows={3} value={cfg.text ?? ""} onChange={(e) => onChange(withOptional({ ...cfg }, "text", e.target.value || undefined))} />
        </Field>
      ),
    });
  parts.push({
    id: "branches",
    title: t.t("Branches"),
    count: branches.length,
    ports: true,
    summary: (
      <>
        {branches.map((b) => (
          <SumRow key={b.port} label={b.label || b.port}>
            {[
              b.note ? clip(b.note, 40) : "",
              cfg.policy === "capacity" && b.capacity ? t.t("max {{n}} teams", { n: b.capacity }) : "",
              b.condition?.op ? t.t("only when…") : "",
            ]
              .filter(Boolean)
              .join(" · ") || <SumNone>{t.t("always offered")}</SumNone>}
          </SumRow>
        ))}
      </>
    ),
    editor: (
      <>
      {branches.map((b, i) => (
        <div key={b.port} className="box">
          <div className="box__row">
            <input
              className="field__input"
              value={b.label ?? ""}
              placeholder={b.port}
              onChange={(e) => setBranch(i, { ...b, label: e.target.value })}
              aria-label={t.t("Branch label")}
            />
            {cfg.policy === "capacity" && (
              <NumberField
                label={t.t("Max teams")}
                value={b.capacity}
                onChange={(n) => setBranch(i, withOptional({ ...b }, "capacity", n))}
              />
            )}
            <Button
              type="button"
              variant="ghost" size="icon" className="danger"
              disabled={branches.length <= 1}
              onClick={() => onChange({ ...cfg, branches: branches.filter((_, j) => j !== i) })}
              aria-label={t.t("Remove")}
              title={t.t("Remove")}
           >
              <Trash2 size={ICON.sm} />
            </Button>
          </div>
          {cfg.policy === "choice" && (
            <details className="box__more" open={!!(b.note || b.image)}>
              <summary>{t.t("Tile: subtitle and picture")}</summary>
              <input
                className="field__input"
                value={b.note ?? ""}
                placeholder={t.t("A line under the label")}
                aria-label={t.t("Subtitle")}
                onChange={(e) => setBranch(i, withOptional({ ...b }, "note", e.target.value || undefined))}
              />
              <MediaEditor
                single
                media={b.image ? [b.image] : undefined}
                onChange={(m) => setBranch(i, withOptional({ ...b }, "image", m?.[0]))}
              />
            </details>
          )}
          <details className="box__more" open={!!b.condition?.op}>
            <summary>{t.t("Only offer when…")}</summary>
            <ConditionEditor
              graph={graph}
              value={b.condition ?? { op: "" }}
              onChange={(c) => setBranch(i, withOptional({ ...b }, "condition", c.op ? c : undefined))}
            />
          </details>
        </div>
      ))}
      <button
        type="button"
        className="add-btn"
        onClick={() => {
          const port = nextBranchPort(branches.map((b) => b.port));
          onChange({ ...cfg, branches: [...branches, { port, label: port.toUpperCase() }] });
        }}
      >
        <Plus size={ICON.sm} aria-hidden="true" />
        {t.t("Add branch")}
      </button>
    
      </>
    ),
  });
  return parts;
}

/**
 * A crossroads (a switch node): which answer it reads, and the paths it
 * can take. A path picks answers from the puzzle's own accepted answers,
 * by reference — so correcting a spelling in the puzzle keeps the path
 * working. Typed answers remain, folded away, for open questions whose
 * puzzle accepts anything. "Any other answer" is always there.
 */
function switchParts(node: Node, graph: Graph, onEdit: StepEdit, t: T): Part[] {
  const cfg: SwitchConfig = node.switch ?? {};
  const cases = cfg.cases ?? [];
  const puzzles = graph.nodes.filter((n) => n.type === "puzzle");
  // Answers come from the chosen puzzle, or from the puzzles wired
  // straight in when the crossroads reads "the answer just given".
  const sources = cfg.from ? [cfg.from] : puzzlesInto(graph, node.slug);
  const options = sources.flatMap((s) => answerOptions(graph, s));
  const titleOf = (slug: string) => nodeBySlug(graph, slug)?.title || slug;

  const setCfg = (g: Graph, next: SwitchConfig) => onEdit(g, (n) => ({ ...n, switch: next }));
  const setCase = (g: Graph, i: number, c: Case) => setCfg(g, { ...cfg, cases: cases.map((x, j) => (j === i ? c : x)) });

  const parts: Part[] = [
    {
      id: "source",
      title: t.t("Which answer?"),
      editor: (
        <>
          <select className="field__input" value={cfg.from ?? ""} onChange={(e) => setCfg(graph, withOptional({ ...cfg }, "from", e.target.value || undefined))} aria-label={t.t("Which answer?")}>
            <option value="">{t.t("The answer just given")}</option>
            {puzzles.map((p) => (
              <option key={p.slug} value={p.slug}>
                {t.t("The answer to “{{title}}”", { title: p.title || p.slug })}
              </option>
            ))}
          </select>
          {sources.length === 0 && (
            <p className="field__hint">{t.t("Connect a puzzle to this crossroads, or pick one above, to choose from its answers.")}</p>
          )}
        </>
      ),
    },
    {
      id: "paths",
      title: t.t("Paths"),
      hint: t.t("Checked from the top; the first that fits the answer is taken. Anything else takes “Any other answer”."),
      count: cases.length,
      ports: true,
      summary: (
        <>
          {cases.map((c) => (
            <SumRow key={c.port} label={c.label || c.port}>
              {[...(c.answers ?? []).map((ref) => resolveAnswer(graph, ref)?.label ?? t.t("(answer removed)")), ...(c.matchers ?? []).map(matcherLabel)].join(" / ") || (
                <SumNone>{t.t("no answers yet")}</SumNone>
              )}
            </SumRow>
          ))}
          <SumRow label={t.t("Any other answer")}>
            <SumNone>{t.t("everything else")}</SumNone>
          </SumRow>
        </>
      ),
      editor: (
        <>
      {cases.map((c, i) => {
        const chosen = c.answers ?? [];
        const free = options.filter((o) => !o.ref || !chosen.includes(o.ref));
        return (
          <div key={c.port} className="box">
            <div className="box__row">
              <input
                className="field__input"
                value={c.label ?? ""}
                placeholder={c.port}
                onChange={(e) => setCase(graph, i, { ...c, label: e.target.value })}
                aria-label={t.t("Path name")}
              />
              <Button variant="ghost" size="icon" className="danger" onClick={() => setCfg(graph, { ...cfg, cases: cases.filter((_, j) => j !== i) })} aria-label={t.t("Remove")} title={t.t("Remove")}>
                <Trash2 size={ICON.sm} />
              </Button>
            </div>

            <div className="answer-chips">
              {chosen.map((ref) => {
                const a = resolveAnswer(graph, ref);
                return (
                  <span key={ref} className={"answer-chip" + (a ? "" : " is-gone")}>
                    {a ? a.label : t.t("(answer removed)")}
                    {a && sources.length > 1 && <small> · {titleOf(a.node)}</small>}
                    <button
                      type="button"
                      aria-label={t.t("Remove")}
                      onClick={() => setCase(graph, i, withOptional({ ...c }, "answers", chosen.filter((r) => r !== ref).length ? chosen.filter((r) => r !== ref) : undefined))}
                    >
                      ×
                    </button>
                  </span>
                );
              })}
              {free.length > 0 && (
                <select
                  className="field__input answer-add"
                  value=""
                  aria-label={t.t("Add an answer")}
                  onChange={(e) => {
                    const opt = free[Number(e.target.value)];
                    if (!opt) return;
                    const { graph: g, ref } = referAnswer(graph, opt);
                    setCase(g, i, { ...c, answers: [...chosen, ref] });
                  }}
                >
                  <option value="">{t.t("+ Add an answer…")}</option>
                  {free.map((o, k) => (
                    <option key={k} value={k}>
                      {sources.length > 1 ? `${titleOf(o.node)}: ${o.label}` : o.label}
                    </option>
                  ))}
                </select>
              )}
            </div>

            <details className="box__more" open={(c.matchers?.length ?? 0) > 0 || options.length === 0}>
              <summary>{t.t("Or type answers")}</summary>
              <p className="field__hint">{t.t("For open questions, where the puzzle accepts any answer. Typed answers do not follow spelling fixes in the puzzle.")}</p>
              <MatcherList
                matchers={c.matchers ?? []}
                onChange={(matchers) => setCase(graph, i, withOptional({ ...c }, "matchers", matchers.length ? matchers : undefined))}
              />
            </details>
          </div>
        );
      })}
      <button
        type="button"
        className="add-btn"
        onClick={() => {
          const port = nextBranchPort(cases.map((c) => c.port));
          setCfg(graph, { ...cfg, cases: [...cases, { port, label: port.toUpperCase() }] });
        }}
      >
        <Plus size={ICON.sm} aria-hidden="true" />
        {t.t("Add path")}
      </button>
    
        </>
      ),
    },
  ];
  return parts;
}

/**
 * A split: the text the team reads as it divides, and its groups. Each
 * group is a path, wired to its own steps and on to one join; a role
 * takes its player down the path, and the players a role does not claim
 * are shared out evenly — so a crowd needs no roles at all.
 */
function splitParts(node: Node, onChange: (n: Node) => void, graph: Graph, t: T): Part[] {
  const cfg: SplitConfig = node.split ?? {};
  const paths = cfg.paths ?? [];
  const roles = (graph.roles ?? []).filter((r) => !r.secret);
  // The phones name a path for its role as internal/graph.RoleName does:
  // any role's name, secret or not, else the slug.
  const roleName = (slug: string) => graph.roles?.find((r) => r.slug === slug)?.name || slug;
  // A path's role that is gone, or secret, which a path cannot take: shown so it can be cleared.
  const badRole = (slug: string | undefined): "gone" | "secret" | undefined => {
    if (!slug) return undefined;
    const r = graph.roles?.find((x) => x.slug === slug);
    return !r ? "gone" : r.secret ? "secret" : undefined;
  };
  // Through onChange, as every edit of the step itself: in a translation
  // the texts become translations, and a suggestion edits its draft.
  const setCfg = (next: SplitConfig) => onChange({ ...node, split: next });
  const setPaths = (next: NonNullable<SplitConfig["paths"]>) => setCfg({ ...cfg, paths: next });
  return [
    {
      id: "text",
      title: t.t("As the team splits"),
      summary: cfg.text ? <SumRow>{cfg.text}</SumRow> : <SumNone>{t.t("no text")}</SumNone>,
      editor: (
        <Field label={t.t("What the groups are off to do")}>
          <MarkdownArea className="field__input" value={cfg.text ?? ""} onChange={(e) => setCfg(withOptional({ ...cfg }, "text", e.target.value || undefined))} />
        </Field>
      ),
    },
    {
      id: "paths",
      title: t.t("Groups"),
      hint: t.t("Each phone is told its group. A group's role takes its player; everyone else is shared out evenly among the groups. A player in two groups walks them one after the other, and a group no one is in is walked by whoever finishes first."),
      count: paths.length,
      ports: true,
      summary: (
        <>
          {paths.map((p) => (
            <SumRow key={p.port} label={p.label || (p.role ? roleName(p.role) : p.port)}>
              {/* A default role's path takes everyone holding no other role, leaving no one to share out. */}
              {!p.role
                ? t.t("a share of everyone")
                : graph.roles?.some((r) => r.slug === p.role && r.default)
                  ? t.t("everyone holding no other role")
                  : t.t("the {{role}} and a share of everyone else", { role: roleName(p.role) })}
            </SumRow>
          ))}
        </>
      ),
      editor: (
        <>
          {paths.map((p, i) => (
            <div key={p.port} className="box">
              <div className="box__row">
                <input
                  className="field__input"
                  value={p.label ?? ""}
                  placeholder={p.role ? roleName(p.role) : p.port}
                  onChange={(e) => setPaths(paths.map((x, j) => (j === i ? withOptional({ ...x }, "label", e.target.value || undefined) : x)))}
                  aria-label={t.t("Group name")}
                />
                {paths.length > MIN_PATHS && (
                  <Button variant="ghost" size="icon" className="danger" onClick={() => setPaths(paths.filter((_, j) => j !== i))} aria-label={t.t("Remove")} title={t.t("Remove")}>
                    <Trash2 size={ICON.sm} />
                  </Button>
                )}
              </div>
              {!p.label && !p.role && (
                <span className="field__hint zone-here__warn">{t.t("No name or role: the phones call this group “{{port}}”.", { port: p.port })}</span>
              )}
              {(roles.length > 0 || !!p.role) && (
                <Field label={t.t("Role")}>
                  <select
                    className="field__input"
                    value={p.role ?? ""}
                    onChange={(e) => setPaths(paths.map((x, j) => (j === i ? withOptional({ ...x }, "role", e.target.value || undefined) : x)))}
                  >
                    <option value="">{t.t("None: a share of everyone")}</option>
                    {p.role && badRole(p.role) === "gone" && <option value={p.role}>{t.t("{{role}} (role removed)", { role: p.role })}</option>}
                    {p.role && badRole(p.role) === "secret" && <option value={p.role}>{t.t("{{role}} (secret role: pick another)", { role: roleName(p.role) })}</option>}
                    {roles
                      .filter((r) => r.slug === p.role || !paths.some((x) => x.role === r.slug))
                      .map((r) => (
                        <option key={r.slug} value={r.slug}>
                          {r.name || r.slug}
                        </option>
                      ))}
                  </select>
                  {badRole(p.role) && (
                    <span className="field__hint zone-here__warn">
                      {badRole(p.role) === "gone" ? t.t("This role no longer exists; choose another or none.") : t.t("A secret role cannot lead a group; choose another or none.")}
                    </span>
                  )}
                </Field>
              )}
            </div>
          ))}
          {paths.length < MAX_PATHS && (
            <button
              type="button"
              className="add-btn"
              onClick={() => {
                const port = nextBranchPort(paths.map((p) => p.port));
                setPaths([...paths, { port, label: contentT(graph.language)("Group {{n}}", { n: port.toUpperCase() }) }]);
              }}
            >
              <Plus size={ICON.sm} aria-hidden="true" />
              {t.t("Add group")}
            </button>
          )}
        </>
      ),
    },
  ];
}

/** a, b, … z, then branch-27, branch-28 — never a port already in use. */
function nextBranchPort(taken: string[]): string {
  const used = new Set(taken);
  for (let c = 0; c < 26; c++) {
    const p = String.fromCharCode(97 + c);
    if (!used.has(p)) return p;
  }
  for (let i = 27; ; i++) if (!used.has(`branch-${i}`)) return `branch-${i}`;
}

// --- effect ----------------------------------------------------------------

function EffectForm({ cfg, graph, onChange, onNewItem, onGraphChange }: { cfg: EffectConfig; graph: Graph; onChange: (c: EffectConfig) => void; onNewItem: ((item: Item) => void) | undefined; onGraphChange: (g: Graph, opts?: StepEditOpts) => void }) {
  const t = useT();
  const { translating } = useContext(EditingAs);
  const openThemes = useContext(OpenThemes);
  const saved = graph.themes ?? [];
  // An item made here is named here, beside the picker that made it.
  const [fresh, setFresh] = useState<string | null>(null);
  const items = graph.items ?? [];
  const newItem = () => {
    const used = new Set(items.map((x) => x.slug));
    let i = 1;
    while (used.has(`item-${i}`)) i++;
    setFresh(`item-${i}`);
    onNewItem?.({ slug: `item-${i}`, name: "" });
  };
  const freshItem = fresh && fresh === cfg.item ? items.find((x) => x.slug === fresh) : undefined;
  return (
    <>
      <Field label={t.t("Does")}>
        <select className="field__input" value={cfg.kind} onChange={(e) => onChange({ kind: e.target.value as EffectConfig["kind"] })}>
          <option value="score">{t.t("Award points")}</option>
          <option value="grant_item">{t.t("Give an item")}</option>
          <option value="counter">{t.t("Change a shared counter")}</option>
          <option value="journal">{t.t("Unlock a journal entry")}</option>
          <option value="email">{t.t("Send an email")}</option>
          <option value="webhook">{t.t("Call a webhook")}</option>
          <option value="theme">{t.t("Change the theme")}</option>
        </select>
      </Field>
      {cfg.kind === "score" && <NumberField label={t.t("Points (negative to deduct)")} value={cfg.points} onChange={(n) => onChange(withOptional({ ...cfg }, "points", n))} />}
      {cfg.kind === "grant_item" && (
        <div className="box__row">
          <ResourceSelect label={t.t("Item")} value={cfg.item} options={items} onChange={(item) => onChange({ ...cfg, item })} {...(onNewItem ? { onNew: newItem } : {})} newLabel={t.t("New item…")} />
          <NumberField label={t.t("How many")} value={cfg.qty} onChange={(n) => onChange(withOptional({ ...cfg }, "qty", n))} />
        </div>
      )}
      {cfg.kind === "grant_item" && freshItem && (
        <Field label={translating ? t.t("Name of the new item in {{lang}}", { lang: translating.mainName }) : t.t("Name of the new item")}
          hint={translating ? t.t("Its main name. Translate it with the adventure's other texts.") : undefined}>
          {/* Asked for in the main language, so it is the main name even here. */}
          <input className="field__input" autoFocus value={freshItem.name ?? ""}
            onChange={(e) => onGraphChange({ ...graph, items: items.map((x) => (x.slug === freshItem.slug ? { ...x, name: e.target.value } : x)) }, { main: true })} />
        </Field>
      )}
      {cfg.kind === "counter" && (
        <div className="box__row box__row--wrap">
          <ResourceSelect label={t.t("Counter")} value={cfg.counter} options={graph.counters ?? []} onChange={(counter) => onChange({ ...cfg, counter })} />
          <select className="field__input" value={cfg.op ?? "add"} onChange={(e) => onChange({ ...cfg, op: e.target.value as "add" | "set" })} aria-label={t.t("Operation")}>
            <option value="add">{t.t("add")}</option>
            <option value="set">{t.t("set to")}</option>
          </select>
          <NumberField label={t.t("Value")} value={cfg.value} onChange={(n) => onChange(withOptional({ ...cfg }, "value", n))} />
        </div>
      )}
      {cfg.kind === "journal" && (
        <ResourceSelect label={t.t("Entry")} value={cfg.journal_entry} options={(graph.journal ?? []).map((j) => ({ slug: j.slug, name: j.title ?? j.slug }))} onChange={(journal_entry) => onChange({ ...cfg, journal_entry })} />
      )}
      {cfg.kind === "email" && (
        <>
          <Field label={t.t("Subject")}>
            <input className="field__input" value={cfg.subject ?? ""} onChange={(e) => onChange({ ...cfg, subject: e.target.value })} />
          </Field>
          <Field label={t.t("Message")} hint={t.t("Sent to the team's contact email after its move; teams without one get nothing. {{team}}, {{event}} and {{step}} are filled in.")}>
            <MarkdownArea className="field__input" rows={5} value={cfg.body ?? ""} onChange={(e) => onChange({ ...cfg, body: e.target.value })} />
          </Field>
          <EmailStepPreview subject={cfg.subject ?? ""} body={cfg.body ?? ""} />
        </>
      )}
      {cfg.kind === "webhook" && <WebhookForm cfg={cfg} onChange={onChange} />}
      {cfg.kind === "theme" && (
        <Field label={t.t("Theme")} hint={t.t("Stays until another step changes it.")}>
          <select className="field__input" value={cfg.theme ?? ""} onChange={(e) => onChange(withOptional({ ...cfg }, "theme", e.target.value || undefined))}>
            <option value="" disabled>{t.t("— pick one —")}</option>
            <option value="default">{t.t("Main theme")}</option>
            {saved.filter((th) => th.slug !== graph.main_theme || th.slug === cfg.theme).map((th) => (
              <option key={th.slug} value={th.slug}>{th.name || th.slug}</option>
            ))}
            {/* A built-in theme, from before every theme was the adventure's own. */}
            {cfg.theme && THEMES[cfg.theme] && (
              <option value={cfg.theme}>{({ dark: t.t("Dark"), night: t.t("Night"), alarm: t.t("Alarm"), parchment: t.t("Parchment") } as Record<string, string>)[cfg.theme] ?? cfg.theme}</option>
            )}
            {cfg.theme && cfg.theme !== "default" && !THEMES[cfg.theme] && !saved.some((th) => th.slug === cfg.theme) && <option value={cfg.theme}>{cfg.theme}</option>}
          </select>
        </Field>
      )}
      {cfg.kind === "theme" && openThemes && (
        <Button size="sm" onClick={() => openThemes(saved.some((th) => th.slug === cfg.theme) ? cfg.theme : undefined)}>
          {saved.some((th) => th.slug === cfg.theme) ? t.t("Edit this theme…") : t.t("Make or edit themes…")}
        </Button>
      )}
    </>
  );
}

/**
 * How the email a step sends will reach a team: in the organisation's
 * look, with a team's and an event's names filled in as samples. Each
 * event can send in a theme of its own; this shows the organisation's.
 */
function EmailStepPreview({ subject, body }: { subject: string; body: string }) {
  const t = useT();
  const session = useSession();
  const [open, setOpen] = useState(false);
  const [preview, setPreview] = useState<emails.Preview | null>(null);
  useEffect(() => {
    if (!open) return;
    const ac = new AbortController();
    emails
      .previewDraft({ kind: "game_email", subject: subject || t.t("Your subject"), body: body || t.t("Your message to {{team}}."), step: t.t("this step") }, ac.signal)
      .then(setPreview)
      .catch(() => {});
    return () => ac.abort();
  }, [open, subject, body, t]);
  const user = session.state.status === "authenticated" ? session.state.user : null;
  const from = user?.memberships.find((m) => m.org_id === user.org_id)?.org_name ?? siteName();
  return (
    <>
      <Button variant="ghost" size="sm" onClick={() => setOpen(true)}>
        <Eye size={ICON.sm} />
        {t.t("Preview the email")}
      </Button>
      {open && (
        <Dialog wide title={t.t("Preview the email")} onClose={() => setOpen(false)} footer={<Button onClick={() => setOpen(false)}>{t.t("Close")}</Button>}>
          <EmailPreview
            preview={preview}
            from={from}
            onSendTest={() => emails.sendMeTest({ kind: "game_email", subject: subject || t.t("Your subject"), body: body || t.t("Your message to {{team}}."), step: t.t("this step") })}
          />
        </Dialog>
      )}
    </>
  );
}

// --- small building blocks ---------------------------------------------------

/**
 * Journal notes the team gains on reaching the step — a clue written down
 * as it is read. The notes themselves are written under Adventure
 * settings → Journal.
 */
function UnlocksField({ graph, value, onChange }: { graph: Graph; value: string[] | undefined; onChange: (v: string[]) => void }) {
  const t = useT();
  const entries = graph.journal ?? [];
  const picked = value ?? [];
  const titleOf = (slug: string) => entries.find((e) => e.slug === slug)?.title || slug;
  return (
    <Field
      label={t.t("Notes for the journal")}
      hint={entries.length ? t.t("Added to the team's journal when it reaches this step.") : t.t("Write notes under Adventure settings → Journal, then pick them here.")}
    >
      {picked.length > 0 && (
        <div className="chips">
          {picked.map((s) => (
            <span key={s} className="chip concept--journal">
              {titleOf(s)}
              <button type="button" className="chip__x" aria-label={t.t("Remove")} onClick={() => onChange(picked.filter((x) => x !== s))}>
                ×
              </button>
            </span>
          ))}
        </div>
      )}
      {entries.some((e) => !picked.includes(e.slug)) && (
        <select className="field__input" value="" onChange={(e) => e.target.value && onChange([...picked, e.target.value])} aria-label={t.t("Add a note")}>
          <option value="">{t.t("+ Add a note…")}</option>
          {entries
            .filter((e) => !picked.includes(e.slug))
            .map((e) => (
              <option key={e.slug} value={e.slug}>
                {e.title || e.slug}
              </option>
            ))}
        </select>
      )}
    </Field>
  );
}

/**
 * A webhook: where, how, and with which headers. The body is the team and
 * step as JSON; GET and DELETE carry them in the query instead.
 */
function WebhookForm({ cfg, onChange }: { cfg: EffectConfig; onChange: (c: EffectConfig) => void }) {
  const t = useT();
  const headers = cfg.headers ?? [];
  const setHeaders = (next: { name: string; value: string }[]) => onChange(withOptional({ ...cfg }, "headers", next.length ? next : undefined));
  const bodyless = cfg.method === "GET" || cfg.method === "DELETE";
  return (
    <>
      <div className="box__row">
        <label className="field webhook__method">
          <span className="field__label">{t.t("Method")}</span>
          <select className="field__input" value={cfg.method ?? "POST"} onChange={(e) => onChange(withOptional({ ...cfg }, "method", e.target.value === "POST" ? undefined : (e.target.value as WebhookMethod)))}>
            {WEBHOOK_METHODS.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        </label>
        <label className="field" style={{ flex: 1, minWidth: 0 }}>
          <span className="field__label">{t.t("URL")}</span>
          <input className="field__input" type="url" value={cfg.url ?? ""} placeholder="https://" onChange={(e) => onChange({ ...cfg, url: e.target.value })} />
        </label>
      </div>
      <span className="field__label">{t.t("Headers")}</span>
      {headers.map((h, i) => (
        <div key={i} className="box__row webhook__header">
          <input
            className="field__input"
            value={h.name}
            placeholder={t.t("Name, such as Authorization")}
            aria-label={t.t("Header name")}
            onChange={(e) => setHeaders(headers.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)))}
          />
          <input
            className="field__input"
            value={h.value}
            placeholder={t.t("Value")}
            aria-label={t.t("Header value")}
            onChange={(e) => setHeaders(headers.map((x, j) => (j === i ? { ...x, value: e.target.value } : x)))}
          />
          <Button variant="ghost" size="icon" className="danger" onClick={() => setHeaders(headers.filter((_, j) => j !== i))} aria-label={t.t("Remove")}>
            <X size={ICON.sm} />
          </Button>
        </div>
      ))}
      <button type="button" className="add-btn concept--effect" onClick={() => setHeaders([...headers, { name: "", value: "" }])}>
        <Plus size={ICON.sm} aria-hidden="true" />
        {t.t("Add header")}
      </button>
      <p className="field__hint">
        {bodyless
          ? t.t("Sent once per team as it passes, with event_id, team_id, team, node and queued_at in the query. Retried for a day if the server fails.")
          : t.t("Sent once per team as it passes, with event_id, team_id, team, node and queued_at as JSON. Retried for a day if the server fails.")}
      </p>
      {headers.length > 0 && (
        <p className="field__hint">{t.t("Header values are saved in the adventure: anyone who can open or export it can read them. Use a key meant for this, not a personal password.")}</p>
      )}
    </>
  );
}
