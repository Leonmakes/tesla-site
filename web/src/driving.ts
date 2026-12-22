function driveDuration(a: string, b: string): number {
  return Math.round((Date.parse(b)-Date.parse(a))/60000);
}

function driveMonthOptions(active: string): string {
  return Object.keys(DATA.months).sort().reverse().map(key =>
    `<option value="${esc(key)}" ${key===active?'selected':''}>${key.slice(0,4)} 年 ${Number(key.slice(5))} 月</option>`).join('');
}

function driveRoute(t: DemoTrip): string {
  return `${esc(t.from)} <span class="drive-arrow">→</span> ${esc(t.to)}`;
}

interface DriveSeries {
  segments: { at:string; value:number }[][];
  name: string;
  unit: string;
  low: number;
  high: number;
  secondary?: boolean;
}

function driveLinePlot(series: DriveSeries[], start: string, end: string, name: string): string {
  return `<div class="drive-plot">${chartSlot(W => {
  const right = W - (series[1] ? 34 : 8);
  const x = (at:string) => 40 + (Date.parse(at)-Date.parse(start))/Math.max(1,Date.parse(end)-Date.parse(start))*(right-40);
  const y = (v:number,s:DriveSeries) => 117 - (v-s.low)/Math.max(.01,s.high-s.low)*92;
  const lines = series.map(s => s.segments.map(seg => {
    if (!seg.length) return '';
    const points = seg.map(p => `${x(p.at).toFixed(2)},${y(p.value,s).toFixed(2)}`).join(' ');
    return `<g class="${s.secondary?'drive-curve-secondary':'drive-curve'}"><polyline points="${points}"/>${
      seg.map(p=>`<circle cx="${x(p.at).toFixed(2)}" cy="${y(p.value,s).toFixed(2)}" r="3"/>`).join('')}</g>`;
  }).join('')).join('');
  const guides = [0,.5,1].map(f=>{
    const row = 117 - f*92;
    const label = (s:DriveSeries) => fmt(s.low+(s.high-s.low)*f,0);
    return `<path class="drive-guide" d="M40 ${row}H${right}"/><text x="32" y="${row+4}" text-anchor="end">${label(series[0])}</text>${
      series[1] ? `<text x="${right+7}" y="${row+4}">${label(series[1])}</text>` : ''}`;
  }).join('');
  return `<svg width="${W}" height="146" viewBox="0 0 ${W} 146" role="img" aria-label="${esc(name)}">
    <text x="36" y="13" text-anchor="end">${esc(series[0].unit)}</text>
    ${series[1] ? `<text x="${right+7}" y="13">${esc(series[1].unit)}</text>` : ''}
    ${guides}${lines}<text x="40" y="141">${timeLabel(start)}</text>
    <text x="${right}" y="141" text-anchor="end">${timeLabel(end)}</text></svg>`;
  })}
    <div class="drive-legend">${series.map(s=>`<span><i class="${s.secondary?'drive-dashed':'drive-ink'}"></i>${esc(s.name)}</span>`).join('')}</div></div>`;
}

function driveTripDetails(node:HTMLElement, trip:DemoTrip):void {
  const points = trip.segments.flat();
  const minutes = driveDuration(trip.start,trip.end);
  const km = trip.distance_m/1000;
  const maximum = points.length ? Math.max(...points.map(p=>p.speed_kph)) : 0;
  const heading = `<div class="drive-section-title"><h2>${driveRoute(trip)}</h2><time datetime="${esc(trip.start)}">${dateLabel(trip.start)}</time></div>`;
  const stats = metric('行驶里程',fmt(km),'km') + metric('行程时长',fmt(minutes),'分') +
    metric('平均车速',minutes ? fmt(km*60/minutes,1) : '—','km/h') +
    metric('最高车速',fmt(maximum),'km/h') + metric('行驶用电',fmt(trip.drive_wh/1000,1),'kWh') +
    metric('平均电耗',km ? fmt(trip.drive_wh/km,1) : '—','Wh/km');
  if (!points.length) {
    node.innerHTML=heading+`<div class="drive-stats">${stats}</div><p>暂无轨迹</p>`;
    return;
  }
  const speeds=trip.segments.map(s=>s.map(p=>({at:p.at,value:p.speed_kph})));
  const socs=trip.segments.map(s=>s.map(p=>({at:p.at,value:p.soc_pct})));
  const heights=trip.segments.map(s=>s.map(p=>({at:p.at,value:p.elevation_m})));
  const maxH=Math.max(...points.map(p=>p.elevation_m)), minH=Math.min(...points.map(p=>p.elevation_m));
  let climb=0, descent=0;
  for(const seg of trip.segments) {
    for(let i=1; i<seg.length; i++) {
      const delta=seg[i].elevation_m-seg[i-1].elevation_m;
      if(delta>0) climb+=delta;
      else descent-=delta;
    }
  }
  const gaps=(DATA.months[monthKey(trip.start)].Gaps ?? []).filter(g=>g.TripID===trip.id);
  const speedChart=driveLinePlot([
    {segments:speeds,name:`车速 · 峰值 ${maximum} km/h`,unit:'km/h',low:0,high:Math.max(20,Math.ceil(maximum/20)*20)},
    {segments:socs,name:`电量 · ${points[0].soc_pct}% → ${points[points.length-1].soc_pct}%`,unit:'%',low:0,high:100,secondary:true}
  ],trip.start,trip.end,'车速与电量随时间变化');
  const elevationChart=driveLinePlot([{segments:heights,name:`累计爬升 ${fmt(climb)} m · 下降 ${fmt(descent)} m`,unit:'m',low:Math.floor(minH/10)*10,high:Math.ceil((maxH+1)/10)*10}],
    trip.start,trip.end,'海拔随时间变化；不跨缺段计算高差');
  node.innerHTML=heading+`<div class="drive-stats">${stats}</div>
    <div data-trip-map></div><div class="drive-map-key">
    <span><i class="drive-start"></i>出发 ${timeLabel(trip.start)}</span><span><i class="drive-end"></i>到达 ${timeLabel(trip.end)}</span><span>虚构城市</span></div>
    ${gaps.map(g=>`<p class="drive-gap">轨迹缺段 · ${timeLabel(g.Start)}–${timeLabel(g.End)}（${driveDuration(g.Start,g.End)} 分钟）</p>`).join('')}
    <h3 class="drive-chart-title">车速和电量</h3>${speedChart}
    <h3 class="drive-chart-title">海拔 <small>${fmt(minH)}–${fmt(maxH)} m</small></h3>${elevationChart}`;
  const places=DATA.records.map.places.filter(p=>p.name===trip.from || p.name===trip.to);
  driveInteractiveMap(node.querySelector<HTMLElement>('[data-trip-map]')!, [trip], {zoom:1,basemap:true,places,atlas:false});
}

function renderTrips(root: HTMLElement): void {
  const trips=DATA.records.trips;
  const linked=trips.find(t=>t.id===new URLSearchParams(location.search).get('id'));
  let selected=linked?.id;
  let visible=20;
  let observer:IntersectionObserver|undefined;
  const month=linked ? monthKey(linked.start) : DATA.defaultMonth;
  root.innerHTML=pageLead('行程','','trips')+
    `<div class="wrap drive-content"><div class="drive-toolbar"><label>月份 <select id="trip-month">${driveMonthOptions(month)}</select></label>
    <label><input id="trip-long" type="checkbox">只看 20 km 以上</label><output id="trip-count" aria-live="polite"></output></div>
    <div class="drive-trips-grid"><section aria-label="行程列表"><div class="drive-trip-list" id="trip-list"></div>
    <button type="button" class="drive-more" id="trip-more" hidden>加载更早的行程</button></section>
    <section id="trip-detail" aria-label="行程详情"></section></div></div>`;
  const pickMonth=root.querySelector<HTMLSelectElement>('#trip-month')!;
  const longer=root.querySelector<HTMLInputElement>('#trip-long')!;
  const list=root.querySelector<HTMLElement>('#trip-list')!;
  const detail=root.querySelector<HTMLElement>('#trip-detail')!;
  const more=root.querySelector<HTMLButtonElement>('#trip-more')!;
  const matching=() => trips.filter(t=>monthKey(t.start)===pickMonth.value && (!longer.checked || t.distance_m>20_000))
    .sort((a,b)=>Date.parse(b.start)-Date.parse(a.start));
  function paint() {
    observer?.disconnect();
    const rows=matching();
    const index=rows.findIndex(t=>t.id===selected);
    if(index<0) selected=rows[0]?.id;
    else visible=Math.max(visible,20*Math.ceil((index+1)/20));
    root.querySelector('output')!.textContent=`${rows.length} 次 · ${fmt(rows.reduce((sum,t)=>sum+t.distance_m,0)/1000)} km`;
    const renderRow=(trip:DemoTrip) =>
      `<button type="button" data-trip="${esc(trip.id)}" aria-pressed="${trip.id===selected}" aria-controls="trip-detail">
      <span><strong>${driveRoute(trip)}</strong><small>${dateLabel(trip.start)} · ${timeLabel(trip.start)} · ${driveDuration(trip.start,trip.end)} 分</small></span>
      <b>${fmt(trip.distance_m/1000)} <small>km</small></b></button>`;
    list.innerHTML=rows.slice(0,visible).map(renderRow).join('') || '<p class="drive-empty">此条件下暂无行程。</p>';
    const active=rows.find(t=>t.id===selected);
    if(active) driveTripDetails(detail,active);
    else detail.replaceChildren();
    function appendPage(focusNew:boolean) {
      const first=visible;
      visible+=20;
      list.insertAdjacentHTML('beforeend',rows.slice(first,visible).map(renderRow).join(''));
      if(focusNew) list.querySelectorAll<HTMLButtonElement>('button')[first]?.focus();
      watchLastRow();
    }
    function watchLastRow() {
      observer?.disconnect();
      more.hidden=visible>=rows.length;
      if(!more.hidden && typeof IntersectionObserver!=='undefined' && list.lastElementChild){
        observer=new IntersectionObserver(entries=>{
          if(entries.some(e=>e.isIntersecting)) appendPage(false);
        });
        observer.observe(list.lastElementChild);
      }
    }
    more.onclick=()=>appendPage(true);
    watchLastRow();
  }
  list.addEventListener('click',event=>{
    const button=(event.target as Element).closest<HTMLButtonElement>('button[data-trip]');
    if(!button) return;
    selected=button.dataset.trip;
    const active=trips.find(t=>t.id===selected);
    if(!active) return;
    list.querySelectorAll('button').forEach(b=>b.setAttribute('aria-pressed',String(button===b)));
    driveTripDetails(detail,active);
  });
  const filter=()=>{visible=20;selected=undefined;paint();};
  pickMonth.addEventListener('change',filter);
  longer.addEventListener('change',filter);
  paint();
}
