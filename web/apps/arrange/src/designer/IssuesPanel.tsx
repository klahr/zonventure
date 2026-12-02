import { nodeBySlug, portLabel, type Graph, type Issue } from "@zonventure/graph";
import { useT } from "../i18n.tsx";
import { languageName } from "./Translate.tsx";
import { Button, IssueRow, IssuesButton } from "./dz/ui.tsx";

export type IssueKind = "error" | "warning";

/**
 * The toolbar's error and warning counts, each opening its list; a row
 * shows where the issue is.
 */
export function IssuesPanel({
  graph,
  errors,
  warnings,
  open,
  onOpenChange,
  onJump,
  onPrint,
}: {
  graph: Graph;
  errors: Issue[];
  warnings: Issue[];
  open: IssueKind | null;
  onOpenChange: (open: IssueKind | null) => void;
  /** Shows the step an issue is on. */
  onJump: (issue: Issue) => void;
  /** Shows the print materials, for an issue with one. */
  onPrint: () => void;
}) {
  const t = useT();
  const rows = (list: Issue[]) =>
    list.map((i, k) => (
      <IssueRow
        key={k}
        text={<IssueText graph={graph} issue={i} />}
        actions={
          i.node ? (
            <Button variant="link" onClick={() => onJump(i)}>{t.t("Show")}</Button>
          ) : i.code.startsWith("print.") ? (
            <Button variant="link" onClick={onPrint}>{t.t("Show")}</Button>
          ) : undefined
        }
      />
    ));
  return (
    <>
      <IssuesButton
        kind="error"
        count={errors.length}
        title={t.plural(errors.length, { one: t.t("{{n}} error"), other: t.t("{{n}} errors") })}
        heading={t.plural(errors.length, { one: t.t("{{n}} error to fix before publishing"), other: t.t("{{n}} errors to fix before publishing") })}
        open={open === "error"}
        onOpenChange={(o) => onOpenChange(o ? "error" : null)}
      >
        {rows(errors)}
      </IssuesButton>
      <IssuesButton
        kind="warning"
        count={warnings.length}
        title={t.plural(warnings.length, { one: t.t("{{n}} warning"), other: t.t("{{n}} warnings") })}
        heading={t.plural(warnings.length, { one: t.t("{{n}} warning"), other: t.t("{{n}} warnings") })}
        open={open === "warning"}
        onOpenChange={(o) => onOpenChange(o ? "warning" : null)}
      >
        {rows(warnings)}
      </IssuesButton>
    </>
  );
}

const portLabelFor = (g: Graph, slug: string, port: string) => {
  const n = nodeBySlug(g, slug);
  return n ? portLabel(n, port, g.roles) : port;
};

/**
 * A print material's missing file, in the author's words: the server's
 * check names the language by its code.
 */
function printIssue(issue: Issue, t: ReturnType<typeof useT>): string | null {
  const m = /^print material "(.*)" (is posted but )?has no file for ([a-z-]+)$/.exec(issue.message);
  if (!m || !issue.code.startsWith("print.")) return null;
  const vars = { name: m[1]!, lang: languageName(m[3]!) };
  return m[2] ? t.t("Print material “{{name}}” is posted but has no file in {{lang}}.", vars) : t.t("Print material “{{name}}” has no file in {{lang}}.", vars);
}

function IssueText({ graph, issue }: { graph: Graph; issue: Issue }) {
  const t = useT();
  return (
    <>
      {issue.node && (
        <strong>
          {nodeBySlug(graph, issue.node)?.title || issue.node}
          {issue.port ? ` · ${portLabelFor(graph, issue.node, issue.port)}` : ""}:{" "}
        </strong>
      )}
      {printIssue(issue, t) ?? t.t(issue.message)}
    </>
  );
}
