import type { ReactNode } from "react";
import { Plus, X } from "lucide-react";
import { useT } from "../../i18n.tsx";
import { Button, ICON } from "../dz/ui.tsx";
import { focusAdded } from "../fields.tsx";

/** The inspector's translator, as the part builders take it. */
export type T = ReturnType<typeof useT>;

/**
 * One part of a step's settings. With a summary it is a card showing that
 * digest and opening `editor` on a page of its own; without, the editor
 * sits in the card itself.
 */
export interface Part {
  id: string;
  title: string;
  hint?: string | undefined;
  /** How many items the part holds, shown beside its title. */
  count?: number | undefined;
  summary?: ReactNode;
  editor: ReactNode;
  /** It lists the step's routes, branches or paths — where port issues go. */
  ports?: boolean;
}

/** A digest line: a label, and what it is set to. Empty values say so. */
export function SumRow({ label, children }: { label?: ReactNode; children: ReactNode }) {
  return (
    <span className="isum__row">
      {label !== undefined && <span className="isum__label">{label}</span>}
      <span className="isum__value">{children}</span>
    </span>
  );
}

export function SumNone({ children }: { children: ReactNode }) {
  return <span className="isum__none">{children}</span>;
}

/** 45 → "45 s", 120 → "2 min", 150 → "2 min 30 s". */
export function fmtSecs(t: T, s: number): string {
  if (s < 60) return t.t("{{n}} s", { n: s });
  const m = Math.floor(s / 60);
  const r = s % 60;
  return r ? t.t("{{m}} min {{s}} s", { m, s: r }) : t.t("{{m}} min", { m });
}

export function clip(s: string | undefined, n = 60): string {
  const one = (s ?? "").replace(/\s+/g, " ").trim();
  return one.length > n ? one.slice(0, n - 1) + "…" : one;
}

export function NumberField({ label, value, onChange }: { label: string; value: number | undefined; onChange: (n: number | undefined) => void }) {
  return (
    <label className="field field--num">
      <span className="field__label">{label}</span>
      <input
        className="field__input"
        type="number"
        value={value ?? ""}
        onChange={(e) => onChange(e.target.value === "" ? undefined : Number(e.target.value))}
      />
    </label>
  );
}

// No slug has spaces, so this never names a real resource.
const NEW_RESOURCE = " new";

export function ResourceSelect({ label, value, options, onChange, onNew, newLabel }: { label: string; value: string | undefined; options: { slug: string; name?: string }[]; onChange: (s: string) => void; onNew?: () => void; newLabel?: string }) {
  const t = useT();
  return (
    <label className="field">
      <span className="field__label">{label}</span>
      <select className="field__input" value={value ?? ""} onChange={(e) => (onNew && e.target.value === NEW_RESOURCE ? onNew() : onChange(e.target.value))}>
        <option value="">{t.t("— pick one —")}</option>
        {options.map((o) => (
          <option key={o.slug} value={o.slug}>
            {o.name || o.slug}
          </option>
        ))}
        {onNew && <option value={NEW_RESOURCE}>{newLabel}</option>}
      </select>
    </label>
  );
}

export function ListEditor<T>({
  items,
  make,
  onChange,
  render,
  addLabel,
}: {
  items: T[];
  make: () => T;
  onChange: (items: T[]) => void;
  render: (item: T, set: (next: T) => void) => ReactNode;
  addLabel: string;
}) {
  const t = useT();
  return (
    <div className="list-ed">
      {items.map((item, i) => (
        <div key={i} className="list-ed__item">
          <div className="list-ed__body">{render(item, (next) => onChange(items.map((x, j) => (j === i ? next : x))))}</div>
          <Button variant="ghost" size="icon" className="danger" onClick={() => onChange(items.filter((_, j) => j !== i))} aria-label={t.t("Remove")}>
            <X size={ICON.sm} />
          </Button>
        </div>
      ))}
      <button type="button" className="add-btn" onClick={(e) => {
        onChange([...items, make()]);
        focusAdded(e.currentTarget.parentElement, ":scope > .list-ed__item");
      }}>
        <Plus size={ICON.sm} aria-hidden="true" />
        {addLabel}
      </button>
    </div>
  );
}

/**
 * Set or clear an optional field. With exactOptionalPropertyTypes a field
 * cannot be assigned `undefined`; it has to be absent. Absent also keeps
 * the saved JSON clean, which matters because the server rejects nothing
 * for an absent field but a `null` would be a type error on its side.
 */
export function withOptional<T extends object, K extends keyof T>(obj: T, key: K, value: T[K] | undefined): T {
  const out = { ...obj };
  if (value === undefined || (typeof value === "number" && Number.isNaN(value))) delete out[key];
  else out[key] = value;
  return out;
}
