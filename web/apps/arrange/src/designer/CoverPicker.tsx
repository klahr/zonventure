import { useRef } from "react";
import type { play } from "@zonventure/api";
import { ImagePlus, Trash2 } from "lucide-react";
import { useT } from "../i18n.tsx";
import { Button, ICON } from "./dz/ui.tsx";
import { OneFileInput, useMediaUpload } from "./MediaEditor.tsx";

/**
 * The look's cover picture: a 16:9 picture across the top of a hosted
 * event's join page and the players' welcome, and on the printed cover
 * of a quiz trail, in place of the starter theme's. It is cut to 16:9
 * about its middle; titles sit on its left side.
 */
export function CoverPicker({ brand, setStyle }: { brand: play.Brand; setStyle: (patch: { cover?: number | undefined }) => void }) {
  const t = useT();
  const file = useRef<HTMLInputElement>(null);
  const { busy: uploading, error, uploadOne, ready } = useMediaUpload({ maxDim: 1600, accept: ["image"], wrongKind: t.t("That isn't a picture.") });
  const cover = brand.style?.cover;

  const upload = async (f: File) => {
    const id = await uploadOne(f);
    if (id) setStyle({ cover: id });
  };

  return (
    <div className="look__backdrop">
      <h4>{t.t("Cover picture")}</h4>
      {cover ? <img className="look__cover" src={`/media/${cover}`} alt="" /> : null}
      <div className="look__actions">
        <Button size="sm" disabled={!ready || uploading} onClick={() => file.current?.click()}>
          <ImagePlus size={ICON.sm} aria-hidden />
          {uploading ? t.t("Uploading…") : cover ? t.t("Replace picture") : t.t("Add a cover picture")}
        </Button>
        {cover ? (
          <Button size="sm" disabled={uploading} onClick={() => setStyle({ cover: undefined })}>
            <Trash2 size={ICON.sm} aria-hidden />
            {t.t("Remove")}
          </Button>
        ) : null}
      </div>
      <OneFileInput ref={file} accept="image/*" onFile={(f) => void upload(f)} />
      {error && <div className="alert alert--danger">{error}</div>}
      <p className="field__hint">{t.t("Shown across the top of the join page and the players' welcome, and on a quiz trail's printed cover. Landscape (16:9) works best, with the subject on the right: titles sit on the left.")}</p>
    </div>
  );
}
