import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
// The subpath and the bare maplibre module, not the play-ui barrel and
// ZoneMap: registering the loader must not pull map components, icons
// or block CSS into the entry chunk.
import { setVectorMapLoader, type VectorMapLib } from "@zonventure/play-ui/vectorMap";
import { App } from "./App";
import { loadMapLibre } from "./designer/maplibre.ts";
import { i18nReady } from "./i18n.tsx";
import "./index.css";

// The designer's small zone maps draw from the vector style with the
// MapLibre the big maps already use.
setVectorMapLoader(() => loadMapLibre() as unknown as Promise<VectorMapLib>);

const root = document.getElementById("root");
if (!root) throw new Error("#root missing from index.html");

// Swedish loads on demand; wait for it so the first paint isn't English.
void i18nReady.then(() =>
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  ),
);
