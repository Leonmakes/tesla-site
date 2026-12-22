function renderOverview(root: HTMLElement): void {
  const records = DATA.records;
  const v = records.vehicle;
  const month = DATA.defaultMonth;
  const totals = DATA.months[month];
  const trips = [...records.trips].sort((a,b) => Date.parse(b.start) - Date.parse(a.start)).slice(0,4);
  const charges = [...records.charges].sort((a,b) => Date.parse(b.start) - Date.parse(a.start)).slice(0,3);
  const date = (iso: string) => dateLabel(iso).slice(5) + ' ' + timeLabel(iso);
  const recentTrips = trips.map(t => '<a class="record-row" href="trips.html?id=' + encodeURIComponent(t.id) +
    '"><span class="row-title">' + esc(t.from) + ' <i>→</i> ' + esc(t.to) + '</span><small>' + date(t.start) +
    ' · ' + fmt((Date.parse(t.end)-Date.parse(t.start))/60000) + ' 分钟' +
    (t.distance_m ? ' · ' + fmt(t.drive_wh*1000/t.distance_m, 0) + ' Wh/km' : '') + '</small><strong>' +
    fmt(t.distance_m/1000) + ' <small>km</small></strong></a>').join('');
  const recentCharges = charges.map(c => {
    const cost = DATA.chargeCosts[c.id];
    const fee = cost.fen === null ? '费用待定' : (cost.kind === 'paid' ? '实付 ' : '估算 ') + '¥' + fmt(cost.fen/100,2);
    return '<a class="record-row" href="charging.html?id=' + encodeURIComponent(c.id) + '"><span class="row-title">' +
      esc(c.place) + ' <i>·</i> ' + (c.kind === 'home' ? '家充' : '公共桩') + '</span><small>' +
      date(c.start) + ' · ' + c.start_soc_pct + '% → ' + c.end_soc_pct + '% · ' + fee +
      '</small><strong class="positive">+' + fmt(c.energy_wh/1000) + ' <small>kWh</small></strong></a>';
  }).join('');
  const tyre = (i: number) => '<span><small>' + ['左前','右前','左后','右后'][i] + '</small>' + fmt(v.tire_bar[i],1) + '</span>';
  const monthValues = '<section class="home-summary">' + sectionHead(month.replace('-', ' 年 ') + ' 月', 'stats.html', '月报') +
    '<div class="metrics">' + metric('行驶里程', fmt(totals.DistanceM/1000), 'km') +
    metric('平均电耗', totals.WhPerKm === null ? '暂无数据' : fmt(totals.WhPerKm,2), 'Wh/km') +
    metric('充入电量', fmt(totals.ChargedWh/1000), 'kWh') + metric('充电费用', fmt(totals.KnownCostFen/100,2), '元') +
    '</div></section>';
  let lastMap = '';
  if (trips.length) {
    const t = trips[0];
    lastMap = '<section class="latest-map">' + sectionHead('上一次行程','trips.html?id='+encodeURIComponent(t.id),'查看轨迹') +
      '<div class="panel map-preview">' + tripMap(t) + '<p><b>' + esc(t.from) + ' → ' + esc(t.to) +
      '</b><span>' + fmt(t.distance_m/1000) + ' km</span></p></div></section>';
  }
  const closed = [v.doors_closed ? '车门关闭' : '车门开启', v.windows_closed ? '车窗关闭' : '车窗开启'].join(' · ');
  const carState = '<section class="home-condition">' + sectionHead('车况') + '<div class="panel health"><div class="car-top" role="group" aria-label="胎压，单位 bar">' +
    tyre(0) + carTop() + tyre(1) + tyre(2) + tyre(3) + '</div><dl><div><dt>车锁</dt><dd>' + (v.locked ? '已锁' : '未锁') + '</dd></div><div><dt>门窗</dt><dd>' + closed +
    '</dd></div></dl></div></section>';
  const vital = (label: string, value: string, unit = '', extra = '') => '<div><dt>' + label + '</dt><dd>' + esc(value) + (unit ? '<small>' + unit + '</small>' : '') + extra + '</dd></div>';
  const vitals = '<dl class="vitals">' + vital('电量', fmt(v.soc_pct), '%', socBar(v.soc_pct)) + vital('估算续航', fmt(v.range_km), 'km') +
    vital('总里程', fmt(v.odometer_m/1000), 'km') + vital('软件', v.software_version) + '</dl>';
  root.innerHTML = pageLead(v.name, '停在' + v.last_place + ' · ' + dateLabel(v.as_of) + ' ' + timeLabel(v.as_of), 'overview', vitals) +
    '<div class="wrap home-body"><div class="home-grid">' + lastMap + monthValues + carState +
    '<section class="home-trips">' + sectionHead('最近行程','trips.html','全部行程') + '<div class="panel list">' + recentTrips + '</div></section>' +
    '<section class="home-charges">' + sectionHead('最近充电','charging.html','全部充电') + '<div class="panel list">' + recentCharges + '</div></section></div></div>';
}
