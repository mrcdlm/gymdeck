// Karte mit MapLibre. Wird erst geladen, wenn man eine Strecke öffnet, denn MapLibre ist größer als der Rest der App.
import { addProtocol, type ExpressionSpecification, type LayerSpecification, Map as MapLibre, setWorkerUrl, type StyleSpecification } from 'maplibre-gl'
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?url'
import { ApiError } from './api'
import { Archive } from './pmtiles'
import { type Bounds, boundsOf, type Position } from './route'

export interface MapRoute {
  id: string
  lines: Position[][]
}

export interface RouteMap {
  tilt(on: boolean): void
  fit(): void
  zoom(by: 1 | -1): void
  close(): void
}

setWorkerUrl(workerUrl)

const archives = { karte: new Archive('/api/map/karte.pmtiles'), gelaende: new Archive('/api/map/gelaende.pmtiles') }

addProtocol('gymdeck', async ({ url }, abort) => {
  const [, name, z, x, y] = /^gymdeck:\/\/(\w+)\/(\d+)\/(\d+)\/(\d+)$/.exec(url)!
  const data = await archives[name as keyof typeof archives].tile(Number(z), Number(x), Number(y), abort.signal)
  // Eine leere Kachel ist gültig. Beim Gelände gibt es das nicht, dort bleibt es flach.
  if (!data && name === 'gelaende') throw new ApiError(404, 'Hier gibt es kein Gelände')
  return { data: data ?? new ArrayBuffer(0) }
})

const font = { 'text-font': ['Bricolage Grotesque Variable'] }
const label: ExpressionSpecification = ['coalesce', ['get', 'name:de'], ['get', 'name']]
const halo = { 'text-halo-color': '#1b1722', 'text-halo-width': 1.4 }
const kind = (...kinds: string[]): ExpressionSpecification => ['in', ['get', 'kind'], ['literal', kinds]]
/** Breite in Pixeln je Zoomstufe: Zoom, Breite, Zoom, Breite … */
const width = (...stops: number[]): ExpressionSpecification => ['interpolate', ['exponential', 1.6], ['zoom'], ...stops] as unknown as ExpressionSpecification

/** Ruhige, dunkle Karte in den Pflaumentönen der App, nur Wasser ist blau. Ebenen und Arten beschreibt https://docs.protomaps.com/basemaps/layers */
const baseLayers: LayerSpecification[] = [
  { id: 'land', type: 'background', paint: { 'background-color': '#262030' } },
  { id: 'cover', type: 'fill', source: 'karte', 'source-layer': 'landcover', filter: kind('forest', 'grassland', 'scrub'), paint: { 'fill-color': '#28332f', 'fill-opacity': ['interpolate', ['linear'], ['zoom'], 5, 0.8, 7, 0] } },
  {
    id: 'green',
    type: 'fill',
    source: 'karte',
    'source-layer': 'landuse',
    filter: kind('national_park', 'park', 'cemetery', 'nature_reserve', 'forest', 'wood', 'scrub', 'grassland', 'grass', 'golf_course', 'allotments', 'village_green', 'playground'),
    paint: { 'fill-color': ['match', ['get', 'kind'], ['forest', 'wood'], '#26332f', '#2a3033'], 'fill-opacity': ['interpolate', ['linear'], ['zoom'], 6, 0, 8, 1] },
  },
  { id: 'water', type: 'fill', source: 'karte', 'source-layer': 'water', filter: ['==', ['geometry-type'], 'Polygon'], paint: { 'fill-color': '#1d4a6e' } },
  { id: 'river', type: 'line', source: 'karte', 'source-layer': 'water', filter: kind('river', 'stream', 'canal'), paint: { 'line-color': '#1d4a6e', 'line-width': width(8, 0.5, 14, 2, 18, 8) } },
  { id: 'buildings', type: 'fill', source: 'karte', 'source-layer': 'buildings', minzoom: 13, paint: { 'fill-color': '#3a3149', 'fill-opacity': ['interpolate', ['linear'], ['zoom'], 13, 0, 14.5, 1] } },
  { id: 'path', type: 'line', source: 'karte', 'source-layer': 'roads', minzoom: 12, filter: kind('path', 'other'), paint: { 'line-color': '#8f849e', 'line-width': width(12, 0.4, 15, 1.2, 18, 3), 'line-dasharray': [3, 2] } },
  { id: 'rail', type: 'line', source: 'karte', 'source-layer': 'roads', minzoom: 10, filter: kind('rail'), paint: { 'line-color': '#63577a', 'line-width': width(10, 0.4, 15, 1.4), 'line-dasharray': [5, 2] } },
  { id: 'minor', type: 'line', source: 'karte', 'source-layer': 'roads', minzoom: 11, filter: kind('minor_road'), layout: { 'line-cap': 'round', 'line-join': 'round' }, paint: { 'line-color': '#54486a', 'line-width': width(11, 0.4, 14, 1.8, 18, 12) } },
  { id: 'major', type: 'line', source: 'karte', 'source-layer': 'roads', minzoom: 7, filter: kind('major_road'), layout: { 'line-cap': 'round', 'line-join': 'round' }, paint: { 'line-color': '#74678f', 'line-width': width(7, 0.3, 11, 1.4, 14, 3.5, 18, 18) } },
  { id: 'highway', type: 'line', source: 'karte', 'source-layer': 'roads', minzoom: 5, filter: kind('highway'), layout: { 'line-cap': 'round', 'line-join': 'round' }, paint: { 'line-color': '#9a8bb8', 'line-width': width(5, 0.5, 9, 1.5, 14, 5, 18, 22) } },
  { id: 'border', type: 'line', source: 'karte', 'source-layer': 'boundaries', filter: ['<=', ['get', 'kind_detail'], 4], paint: { 'line-color': '#a79bb8', 'line-width': ['match', ['get', 'kind_detail'], 2, 1.4, 0.7], 'line-opacity': 0.6, 'line-dasharray': [4, 3] } },
]

const labelLayers: LayerSpecification[] = [
  { id: 'river-name', type: 'symbol', source: 'karte', 'source-layer': 'water', minzoom: 12, filter: kind('river', 'canal'), layout: { ...font, 'text-field': label, 'text-size': 12, 'symbol-placement': 'line' }, paint: { 'text-color': '#8fc3ee', ...halo } },
  { id: 'road-name', type: 'symbol', source: 'karte', 'source-layer': 'roads', minzoom: 14, filter: kind('major_road', 'minor_road'), layout: { ...font, 'text-field': label, 'text-size': 12, 'symbol-placement': 'line' }, paint: { 'text-color': '#cfc5da', ...halo } },
  { id: 'lake-name', type: 'symbol', source: 'karte', 'source-layer': 'water', minzoom: 11, filter: ['all', ['==', ['geometry-type'], 'Point'], kind('lake', 'water')], layout: { ...font, 'text-field': label, 'text-size': 12, 'text-max-width': 7 }, paint: { 'text-color': '#8fc3ee', ...halo } },
  { id: 'peak', type: 'symbol', source: 'karte', 'source-layer': 'pois', minzoom: 11, filter: kind('peak'), layout: { ...font, 'text-field': ['concat', '▲ ', label], 'text-size': 12 }, paint: { 'text-color': '#e0d6ff', ...halo } },
  { id: 'district', type: 'symbol', source: 'karte', 'source-layer': 'places', minzoom: 11, filter: kind('neighbourhood', 'macrohood'), layout: { ...font, 'text-field': label, 'text-size': 12, 'text-max-width': 7 }, paint: { 'text-color': '#cfc5da', ...halo } },
  {
    id: 'town',
    type: 'symbol',
    source: 'karte',
    'source-layer': 'places',
    filter: kind('locality'),
    layout: { ...font, 'text-field': label, 'text-max-width': 8, 'symbol-sort-key': ['-', 0, ['coalesce', ['get', 'population_rank'], 0]], 'text-size': ['interpolate', ['linear'], ['coalesce', ['get', 'population_rank'], 0], 4, 13, 11, 19] },
    paint: { 'text-color': '#f6f2fa', ...halo },
  },
]

const ROUTE = '#8fe0b4'
const routeLayers: LayerSpecification[] = [
  { id: 'route-edge', type: 'line', source: 'routes', layout: { 'line-cap': 'round', 'line-join': 'round' }, paint: { 'line-color': '#1b1722', 'line-width': width(8, 5, 14, 9, 18, 14), 'line-opacity': 0.8 } },
  { id: 'route', type: 'line', source: 'routes', layout: { 'line-cap': 'round', 'line-join': 'round' }, paint: { 'line-color': ROUTE, 'line-width': width(8, 3, 14, 5, 18, 8) } },
]
const endLayers: LayerSpecification[] = [
  { id: 'end', type: 'circle', source: 'ends', paint: { 'circle-radius': 7, 'circle-color': ['get', 'color'], 'circle-stroke-color': '#1b1722', 'circle-stroke-width': 2.5 } },
  { id: 'end-name', type: 'symbol', source: 'ends', layout: { ...font, 'text-field': ['get', 'name'], 'text-size': 14, 'text-offset': [0, 1.1], 'text-anchor': 'top', 'text-allow-overlap': true }, paint: { 'text-color': '#f6f2fa', ...halo } },
]

const meets = (a: Bounds, b: Bounds) => a[0] <= b[2] && b[0] <= a[2] && a[1] <= b[3] && b[1] <= a[3]

/** Start und Ziel. Bei einer Runde liegen sie zusammen, dann genügt ein Punkt. */
function ends(lines: Position[][]) {
  const [start, end] = [lines[0]![0]!, lines.at(-1)!.at(-1)!]
  const meters = Math.hypot((start[0] - end[0]) * Math.cos((start[1] * Math.PI) / 180), start[1] - end[1]) * 111_320
  const point = (coordinates: Position, name: string, color: string) => ({ type: 'Feature' as const, properties: { name, color }, geometry: { type: 'Point' as const, coordinates } })
  return meters < 60 ? [point(start, 'Start und Ziel', '#f6f2fa')] : [point(end, 'Ziel', '#f6f2fa'), point(start, 'Start', ROUTE)]
}

interface Options {
  container: HTMLElement
  routes: MapRoute[]
  terrain: boolean
  tilted: boolean
  /** Start und Ziel zeigen */
  single: boolean
  onpick: (id: string) => void
  onerror: () => void
}

/** Öffnet die Karte. null: Keine der Strecken liegt im Gebiet der Kartendaten. Ohne WebGL gibt es einen Fehler. */
export async function openMap({ container, routes, terrain, tilted, single, onpick, onerror }: Options): Promise<RouteMap | null> {
  const [base, heights] = await Promise.all([
    archives.karte.header(),
    // Ohne Gelände bleibt die Karte flach, aber nutzbar.
    terrain ? archives.gelaende.header().catch(() => null) : null,
    // Die Beschriftung zeichnet MapLibre mit der Schrift der App.
    document.fonts.load('400 16px "Bricolage Grotesque Variable"').catch(() => null),
  ])
  if (!routes.some((r) => meets(boundsOf(r.lines), base.bounds))) return null
  const bounds = boundsOf(routes.flatMap((r) => r.lines))

  const tiles = (name: keyof typeof archives, h: typeof base) => ({ tiles: [`gymdeck://${name}/{z}/{x}/{y}`], minzoom: h.minZoom, maxzoom: h.maxZoom, bounds: h.bounds })
  const shade: LayerSpecification = { id: 'shade', type: 'hillshade', source: 'gelaende', paint: { 'hillshade-exaggeration': 0.4, 'hillshade-shadow-color': '#0d0a12', 'hillshade-highlight-color': '#8a7aa8', 'hillshade-accent-color': '#1b1722' } }
  const style: StyleSpecification = {
    version: 8,
    sources: {
      karte: { type: 'vector', ...tiles('karte', base) },
      ...(heights && { gelaende: { type: 'raster-dem' as const, encoding: 'terrarium' as const, tileSize: 512, ...tiles('gelaende', heights) } }),
      routes: {
        type: 'geojson',
        data: { type: 'FeatureCollection', features: routes.map((r) => ({ type: 'Feature', properties: { id: r.id }, geometry: { type: 'MultiLineString', coordinates: r.lines } })) },
      },
      ends: { type: 'geojson', data: { type: 'FeatureCollection', features: single ? ends(routes[0]!.lines) : [] } },
    },
    layers: [...baseLayers.slice(0, 3), ...(heights ? [shade] : []), ...baseLayers.slice(3), ...routeLayers, ...labelLayers, ...endLayers],
    sky: { 'sky-color': '#372f44', 'horizon-color': '#6b5c86', 'fog-color': '#262030', 'sky-horizon-blend': 0.6, 'horizon-fog-blend': 0.6, 'fog-ground-blend': 0.7 },
  }

  const PITCH = 58
  const view = { padding: 44, maxZoom: 16 }
  const map = new MapLibre({
    container,
    style,
    bounds,
    fitBoundsOptions: { ...view, pitch: tilted ? PITCH : 0 },
    maxZoom: 17.5,
    maxPitch: 75,
    attributionControl: false,
  })
  let on = tilted
  const ground = () => heights && map.setTerrain(on ? { source: 'gelaende', exaggeration: 1.4 } : null)
  map.once('style.load', ground)
  map.on('error', ({ error }) => {
    const { name, status } = error as { name?: string; status?: number }
    if (name !== 'AbortError' && status !== 404) onerror()
  })
  const near = ({ x, y }: { x: number; y: number }) => map.queryRenderedFeatures([[x - 14, y - 14], [x + 14, y + 14]], { layers: ['route'] })[0]?.properties['id'] as string | undefined
  if (!single) map.on('click', (e) => {
    const id = near(e.point)
    if (id) onpick(id)
  })

  return {
    tilt(next) {
      on = next
      ground()
      map.easeTo({ pitch: on ? PITCH : 0, ...(!on && { bearing: 0 }) })
    },
    fit: () => void map.fitBounds(bounds, { ...view, pitch: on ? PITCH : 0, bearing: 0 }),
    zoom: (by) => void map.easeTo({ zoom: map.getZoom() + by }),
    close: () => map.remove(),
  }
}
