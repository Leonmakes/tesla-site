interface DriveXY { x: number; y: number }
interface DriveMapView {
  zoom: number;
  basemap: boolean;
  places: DemoPlace[];
  atlas: boolean;
}

let driveDrawingId = 0;

function drivePoints(points: DriveXY[]): string {
  return points.map(point => `${point.x},${point.y}`).join(' ');
}

function driveDistance(a: DriveXY, b: DriveXY): number {
  return Math.hypot(a.x - b.x, a.y - b.y) * DATA.records.map.meters_per_unit;
}

function driveCity(bounds: string, artId: string): string {
  const roads = DATA.records.map.roads.map(road => `<polyline points="${drivePoints(road.points)}"/>`).join('');
  const [x,y,w,h] = bounds.split(' ').map(Number);
  const backdrop = `x="${x}" y="${y}" width="${w}" height="${h}"`;
  return `<defs>
    <pattern id="${artId}-blocks" width="82" height="58" patternUnits="userSpaceOnUse" patternTransform="rotate(-13)">
      <rect width="82" height="58" class="map-ground"/><rect x="3" y="3" width="46" height="27" rx="2" class="map-block"/>
      <rect x="53" y="3" width="24" height="48" rx="2" class="map-block-2"/><rect x="3" y="34" width="46" height="17" rx="2" class="map-block-2"/>
    </pattern>
  </defs>
  <rect ${backdrop} fill="url(#${artId}-blocks)"/>
  <g class="drive-map-road">${roads}</g>`;
}

function driveMapArt(trips: DemoTrip[], view: DriveMapView): string {
  const artId = 'drive-map-' + ++driveDrawingId;
  const paths: DriveXY[][] = trips.flatMap(t => t.segments);
  const allPoints = paths.flat();
  const frame = allPoints;
  if (!frame.length) return '<p class="drive-empty">暂无轨迹</p>';
  const west = Math.min(...frame.map(p => p.x)), east = Math.max(...frame.map(p => p.x));
  const north = Math.min(...frame.map(p => p.y)), south = Math.max(...frame.map(p => p.y));
  const width = Math.max(290, (east - west) * 1.27, (south - north) * 1.72 * 1.30) / view.zoom;
  const height = width / 1.72;
  const bounds = [(east + west - width)/2, (south + north - height)/2, width, height].join(' ');
  const polylines = paths.map(seg => `<polyline class="${view.atlas ? 'atlas-path' : 'track-path'}" points="${drivePoints(seg)}"/>`).join('');
  const circles = view.places.map(p => {
    const anchor = p.x > (east + west) / 2 ? 'end' : 'start';
    const labelX = p.x + (anchor === 'end' ? -1 : 1) * width * .013;
    return `<g><circle cx="${p.x}" cy="${p.y}" r="${width*.004}" class="drive-pin"/>
      <text x="${labelX}" y="${p.y-height*.04}" text-anchor="${anchor}" font-size="${width*.023}">${esc(p.name)}</text></g>`;
  }).join('');
  const last = allPoints.length - 1;
  const marker = (p: DriveXY, color: string) =>
    `<circle cx="${p.x}" cy="${p.y}" r="${width*.010}" class="${color}" stroke-width="${width*.004}"/>`;
  const ends = view.atlas || last < 0 ? '' : marker(allPoints[0], 'drive-pin-start') + marker(allPoints[last], 'drive-pin-end');
  const name = view.atlas ? '虚构城市足迹地图，途经次数多的轨迹较亮' : `${trips[0]?.from ?? ''}到${trips[0]?.to ?? ''}的示例轨迹`;
  return `<svg class="drive-map-svg" viewBox="${bounds}" role="img" aria-label="${esc(name)}" xmlns="http://www.w3.org/2000/svg">
      ${view.basemap ? driveCity(bounds, artId) : ''}
      <g>${polylines}${ends}</g>
      <g class="drive-map-place">${view.basemap ? circles : ''}</g></svg>`;
}

// Also used on both overview layouts, with the same segment breaks as the detail page.
function tripMap(trip: DemoTrip): string {
  const places = DATA.records.map.places.filter(p => p.name === trip.from || p.name === trip.to);
  return driveMapArt([trip], {zoom:1, basemap:true, places, atlas:false});
}

function driveMapControls(baseToggle: boolean): string {
  return `<div class="drive-map-controls">
    ${baseToggle ? `<div class="drive-map-switch" role="group" aria-label="底图">
      <button type="button" data-base="on" aria-pressed="true">底图</button>
      <button type="button" data-base="off" aria-pressed="false">只看轨迹</button></div>` : ''}
    <div class="drive-map-zoom" role="group" aria-label="缩放地图">
      <button type="button" data-zoom="1" aria-label="放大地图">+</button>
      <button type="button" data-zoom="-1" aria-label="缩小地图">−</button>
    </div></div>`;
}

function driveInteractiveMap(node: HTMLElement, trips: DemoTrip[], view: DriveMapView): void {
  node.innerHTML = `<div class="drive-map-shell"><div data-art></div>${driveMapControls(!view.atlas)}</div>`;
  const render = () => {
    node.querySelector<HTMLElement>('[data-art]')!.innerHTML = driveMapArt(trips,view);
    node.querySelectorAll<HTMLButtonElement>('[data-base]').forEach(button =>
      button.setAttribute('aria-pressed',String(view.basemap === (button.dataset.base === 'on'))));
    node.querySelectorAll<HTMLButtonElement>('[data-zoom]').forEach(button => {
      const atLimit = Number(button.dataset.zoom) > 0 ? view.zoom >= 2.5 : view.zoom <= .75;
      button.setAttribute('aria-disabled',String(atLimit));
    });
  };
  node.querySelectorAll<HTMLButtonElement>('button').forEach(button => button.addEventListener('click', () => {
    if (button.getAttribute('aria-disabled') === 'true') return;
    if (button.dataset.base) view.basemap = button.dataset.base === 'on';
    if (button.dataset.zoom) view.zoom = Math.max(.75,Math.min(2.5,view.zoom + .25 * Number(button.dataset.zoom)));
    render();
  }));
  render();
}

function renderMap(root: HTMLElement): void {
  const records = DATA.records;
  const years = [...new Set(records.trips.map(t => monthKey(t.start).slice(0,4)))].sort().reverse();
  root.innerHTML = pageLead('足迹','','map') +
    `<div class="wrap drive-content">
    <div class="drive-toolbar">
      <label>时间 <select id="atlas-period"><option value="all">全部</option>${years.map(year=>`<option value="${year}">${year} 年</option>`).join('')}<option value="recent">最近 90 天</option></select></label>
      <label><input id="atlas-labels" type="checkbox" checked>显示常去地点</label>
    </div>
    <div class="drive-atlas-layout"><section aria-label="足迹地图"><div id="atlas-canvas"></div>
      <div class="drive-map-key"><span><i class="drive-heat"></i>常走的路</span><span>虚构城市</span></div>
      </section><section class="drive-places"><h2>常去的地方</h2><ol id="atlas-rank"></ol></section></div>
    <div id="atlas-summary" class="drive-stats" aria-live="polite"></div></div>`;
  const period = root.querySelector<HTMLSelectElement>('#atlas-period')!;
  const labels = root.querySelector<HTMLInputElement>('#atlas-labels')!;
  function show() {
    const asOf = Date.parse(records.vehicle.as_of);
    const trips = records.trips.filter(trip => {
      if (period.value === 'recent') return Date.parse(trip.start) > asOf-90*86400000 && Date.parse(trip.start) <= asOf;
      return period.value === 'all' || monthKey(trip.start).slice(0,4) === period.value;
    });
    const roadIds = new Set(trips.flatMap(trip => trip.road_ids));
    const length = records.map.roads.filter(r => roadIds.has(r.id)).reduce((sum,r) => sum + r.length_m,0);
    const counts = new Map<string,number>();
    for (const trip of trips) counts.set(trip.to,(counts.get(trip.to) ?? 0)+1);
    const places = records.map.places.filter(p => counts.has(p.name))
      .sort((a,b) => (counts.get(b.name)!-counts.get(a.name)!) || a.name.localeCompare(b.name,'zh'));
    driveInteractiveMap(root.querySelector<HTMLElement>('#atlas-canvas')!,trips,
      {zoom:1,basemap:true,places:labels.checked ? places : [],atlas:true});
    root.querySelector<HTMLElement>('#atlas-rank')!.innerHTML = places.length
      ? places.map(p => `<li><span>${esc(p.name)}</span><b>${counts.get(p.name)} 次</b></li>`).join('')
      : '<li class="drive-empty">暂无可显示地点</li>';
    const home = records.map.places.find(p => p.role === 'home');
    const allPoints = trips.flatMap(t => t.segments.flat());
    const farthest = home && allPoints.length ? Math.max(...allPoints.map(p => driveDistance(home,p)))/1000 : null;
    const earliest = trips.map(t=>t.start).sort()[0];
    root.querySelector<HTMLElement>('#atlas-summary')!.innerHTML =
      metric('不同道路',fmt(length/1000,1),'km') + metric('到访地点',String(places.length),'处') +
      metric('离家最远',farthest === null?'暂无数据':fmt(farthest,1), farthest !== null?'km':'') +
      metric('首条行程',earliest ? monthKey(earliest) : '暂无数据');
  }
  period.addEventListener('change',show);
  labels.addEventListener('change',show);
  show();
}
