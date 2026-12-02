import { useCallback, useEffect, useRef, useState } from "react";
import { adventures } from "@zonventure/api";
import type { Envelope, Graph, Report } from "@zonventure/graph";
import { errorText } from "../ui/load.ts";

export type Published = { version: number; label?: string } | null;

/** A version being looked at instead of the draft (read-only). */
export type Preview = { version: number; graph: Graph };

/**
 * Version history: the list of published versions, previewing one in
 * place of the draft, restoring it, and labelling versions.
 */
export function useVersionHistory({
  slug,
  version,
  ready,
  published,
  setPublished,
  setPreview,
  showHistory,
  deselect,
  restoreGraph,
  onError,
}: {
  slug: string;
  /** The version the designer was opened on, if any: previewed once loaded. */
  version: number | undefined;
  ready: boolean;
  published: Published;
  setPublished: (p: Published) => void;
  setPreview: (p: Preview | null) => void;
  /** Turns the right-hand slot to the history panel. */
  showHistory: () => void;
  deselect: () => void;
  /** Makes g the draft, as an undoable edit. */
  restoreGraph: (g: Graph) => void;
  onError: (message: string) => void;
}) {
  const [versions, setVersions] = useState<adventures.GraphVersion[] | null>(null);
  const [labelEditing, setLabelEditing] = useState<adventures.GraphVersion | null>(null);

  const loadVersions = useCallback(async () => {
    try {
      setVersions((await adventures.listVersions(slug)).versions);
    } catch {
      setVersions([]);
    }
  }, [slug]);

  const openHistory = () => {
    showHistory();
    setVersions(null);
    void loadVersions();
  };

  const previewVersion = async (v: number) => {
    try {
      const r = await adventures.getVersion<Envelope, Report>(slug, v);
      setPreview({ version: v, graph: r.envelope.graph });
      deselect();
    } catch (e) {
      onError(errorText(e));
    }
  };

  // Opened on a version (an event's link to what it plays): show it once loaded.
  const openedVersion = useRef<number | null>(null);
  useEffect(() => {
    if (!version || openedVersion.current === version || !ready) return;
    openedVersion.current = version;
    openHistory();
    void previewVersion(version);
    // Only the version and loading decide this; the handlers are fresh each render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version, ready]);

  // Restore makes the old version the new draft — undoable, like any edit.
  const restore = (preview: Preview | null) => {
    if (!preview) return;
    setPreview(null);
    restoreGraph(preview.graph);
  };

  const saveLabel = async (v: adventures.GraphVersion, label: string) => {
    setLabelEditing(null);
    try {
      await adventures.labelVersion(slug, v.version, label);
      void loadVersions();
      if (published?.version === v.version) setPublished({ ...published, label });
    } catch (e) {
      onError(errorText(e));
    }
  };

  return { versions, loadVersions, openHistory, previewVersion, restore, labelEditing, setLabelEditing, saveLabel };
}
