/**
 * Loading MapLibre and choosing its style, apart from the map components
 * so main.tsx can register the loader for StaticMap without pulling the
 * designer's ZoneMap (its icons, ui kit and CSS) into the entry chunk.
 *
 * The library is ~250 KB, so it is imported only when a map first opens:
 * an author who never opens one never downloads it.
 */
type MapLib = typeof import("maplibre-gl");

/**
 * The worker's address, naming the map host. The worker downloads the
 * tiles under the Content-Security-Policy it was served with, and the
 * file is cached as immutable: without the host in its address, a
 * browser keeps a copy whose policy allows only the old map host.
 */
function workerURL(file: string): string {
  const url = new URL(file, location.href);
  const source = mapConfig()?.style_url || mapConfig()?.tile_url || "";
  try {
    url.searchParams.set("map", new URL(source).host);
  } catch {
    /* no map source: the plain address */
  }
  return url.href;
}
let loading: Promise<MapLib> | null = null;
export function loadMapLibre(): Promise<MapLib> {
  // MapLibre looks for its worker beside its own module, which bundling
  // moves; point it at the worker Vite builds instead.
  loading ??= Promise.all([import("maplibre-gl"), import("maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url"), import("maplibre-gl/dist/maplibre-gl.css")]).then(
    ([m, worker]) => {
      m.setWorkerUrl(workerURL(worker.default));
      return m;
    },
    (e: unknown) => {
      // Forget the failure, so the next map to open tries again.
      loading = null;
      throw e;
    },
  );
  return loading;
}

// The operator's map source, set on the page as window.ZV_MAP by
// /assets/map-config.js: a vector style (ZV_MAP_STYLE_URL, OpenFreeMap's
// by default), else raster tiles (ZV_MAP_TILE_URL), else OpenFreeMap's
// style. Read when a map opens: the script is deferred and may run after
// this module has loaded.
const mapConfig = () => (globalThis as { ZV_MAP?: { tile_url?: string; attribution?: string; style_url?: string } }).ZV_MAP;

const rasterStyle = () => ({
  version: 8 as const,
  sources: {
    osm: {
      type: "raster" as const,
      tiles: [mapConfig()?.tile_url ?? ""],
      tileSize: 256,
      maxzoom: 19,
      attribution: mapConfig()?.attribution || "© OpenStreetMap contributors",
    },
  },
  layers: [{ id: "osm", type: "raster" as const, source: "osm" }],
});

export const mapStyle = (): string | ReturnType<typeof rasterStyle> => mapConfig()?.style_url || (mapConfig()?.tile_url ? rasterStyle() : "https://tiles.openfreemap.org/styles/liberty");
