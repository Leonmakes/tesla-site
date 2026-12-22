function reportHighlight(month: string): string {
  const s = DATA.months[month];
  if (!s) return '<p class="ins-empty">这个月暂无记录。</p>';
  const values = [
    ['里程', 'distance', fmt(s.DistanceM / 1000), 'km'],
    ['平均电耗', 'consumption', s.WhPerKm == null ? '暂无数据' : fmt(s.WhPerKm, 2), s.WhPerKm == null ? '' : 'Wh/km'],
    ['充入量', 'energy', fmt(s.ChargedWh / 1000), 'kWh'],
    [s.UnpricedCharges ? '已知费用小计' : '充电费用', 'cost', fmt(s.KnownCostFen / 100, 2), '元'],
  ];
  return `<div class="report-highlight" data-report-month="${esc(month)}">${values.map(([label, key, value, unit]) =>
    `<div><span class="ins-metric-label">${label}</span><strong><span data-value="${key}">${esc(value)}</span> <small>${unit}</small></strong></div>`).join('')}</div>`;
}

function reportDistanceChart(keys: string[], year: string): string {
  const yearKm = keys.reduce((sum, k) => sum + DATA.months[k].DistanceM, 0) / 1000;
  const high = Math.max(1, ...keys.map(k => DATA.months[k].DistanceM / 1000));
  const graph = `<div class="ins-panel">${chartSlot(W => {
    const slot = W/12, wide = slot >= 40;
    const bars = Array.from({length: 12}, (_, i) => {
      const month = `${year}-${String(i + 1).padStart(2, '0')}`, s = DATA.months[month];
      const km = s ? s.DistanceM / 1000 : 0, height = 150 * km / high, x = (i + .5) * slot, bar = Math.min(44, slot * .62);
      return `${km > 0 ? `<rect x="${x - bar/2}" y="${184 - height}" width="${bar}" height="${height}" class="${month === DATA.defaultMonth ? 'ins-bar-now' : 'ins-bar'}"/><text x="${x}" y="${177 - height}" text-anchor="middle">${fmt(km, 0)}</text>`
        : `<line class="ins-bar-empty" x1="${x - 7}" x2="${x + 7}" y1="184" y2="184"/>`}<text x="${x}" y="204" text-anchor="middle">${i + 1}${wide ? ' 月' : ''}</text>`;
    }).join('');
    return `<svg class="ins-year-graph" width="${W}" height="210" viewBox="0 0 ${W} 210" role="img" aria-label="${year}年每月里程，单位 km，详见逐月明细"><line x1="0" x2="${W}" y1="184" y2="184" class="ins-grid"/>${bars}</svg>`;
  })}</div>`;
  return insightSection('每月里程', graph, `${year} 年合计 ${fmt(yearKm)} km`);
}

function reportMonthlyTable(keys: string[]): string {
  const rows = keys.slice().reverse().map(k => {
    const s = DATA.months[k];
    return `<tr><th scope="row">${Number(k.slice(5))} 月</th><td>${fmt(s.DistanceM / 1000)} km</td><td>${s.TripCount}</td>
      <td>${s.WhPerKm == null ? '暂无数据' : fmt(s.WhPerKm, 2) + ' Wh/km'}</td><td>${s.ChargeCount}</td>
      <td>${fmt(s.ChargedWh / 1000)} kWh</td><td>${fmt(s.PaidFen / 100, 2)}</td><td>${fmt(s.EstimatedFen / 100, 2)}</td>
      <td>${fmt(s.KnownCostFen / 100, 2)}${s.UnpricedCharges ? '<small>有未定价记录</small>' : ''}</td></tr>`;
  }).join('');
  return insightSection('逐月明细', `<div class="ins-scroll" tabindex="0" role="region" aria-label="逐月明细，可横向滚动">
    <table><thead><tr>${['月份','里程','行程 / 次','平均电耗','充电 / 次','充入量','实付 / 元','估算 / 元','费用合计 / 元'].map(t => `<th scope="col">${t}</th>`).join('')}</tr></thead>
    <tbody>${rows || '<tr><td colspan="9">暂无数据</td></tr>'}</tbody></table></div>`);
}

function climateShareView(year: string): string {
  const months = Object.keys(DATA.months).filter(k => k.startsWith(year + '-')).sort();
  const rows = months.map(month => {
    const share = DATA.months[month].ClimateSharePct;
    return `<li><span>${Number(month.slice(5))} 月</span>
      ${share == null ? '<span class="ins-missing-rule" aria-hidden="true"></span><strong>暂无数据</strong>' :
        `<meter min="0" max="100" value="${share}" aria-label="${esc(month)} 空调和电池加热用电占比"></meter><strong>${fmt(share, 1)}%</strong>`}</li>`;
  }).join('');
  return `<div class="ins-panel"><h3>空调和电池加热占比</h3><ul class="ins-climate">${rows}</ul>
    <p>只计 10 km 及以上行程。两项用电之和除以这些行程的总用电，分项缺测时显示“暂无数据”。</p></div>`;
}

function reportTemperature(year: string): string {
  const trips = DATA.records.trips.filter(t => monthKey(t.start).startsWith(year + '-') &&
    t.distance_m >= 10000 && typeof t.outside_c === 'number');
  const perKm = (t: DemoTrip) => t.drive_wh * 1000 / t.distance_m;
  const weighted = (group: DemoTrip[]) => {
    const meters = group.reduce((s,t) => s + t.distance_m, 0);
    return meters ? 1000 * group.reduce((s,t) => s + t.drive_wh, 0) / meters : null;
  };
  const points = trips.map(t => ({x: t.outside_c, y: perKm(t), highlight: t.outside_c < 5,
    label: `${t.id} · ${fmt(t.outside_c)} °C · ${fmt(perKm(t), 2)} Wh/km`}));
  const bands = new Map<number, DemoTrip[]>();
  for (const t of trips) {
    const band = Math.floor(t.outside_c / 5);
    const group = bands.get(band) ?? [];
    group.push(t);
    bands.set(band, group);
  }
  const trend = [...bands.keys()].sort((a,b) => a - b).map(b => {
    const group = bands.get(b)!;
    return {x: group.reduce((sum,t) => sum + t.outside_c, 0) / group.length, y: weighted(group)!};
  });
  const cold = trips.filter(t => t.outside_c < 5);
  const mild = trips.filter(t => t.outside_c >= 15 && t.outside_c <= 25);
  const coldRate = weighted(cold), mildRate = weighted(mild);
  const delta = coldRate !== null && mildRate !== null && mildRate > 0 ? 100 * (coldRate / mildRate - 1) : null;
  const min = Math.min(0,...points.map(p => Math.floor(p.x / 5) * 5));
  const max = Math.max(25,...points.map(p => Math.ceil(p.x / 5) * 5));
  const mid = (min + max) / 2;
  const chart = insightChart(points, trend, [min, mid, max], t => fmt(t, t % 1 ? 1 : 0) + ' °C', 'Wh/km', '车外温度与每次行程平均电耗');
  const sampleRows = trips.map(t => `<tr><th scope="row">${esc(t.id)}</th><td>${fmt(t.outside_c)} °C</td><td>${fmt(perKm(t), 2)} Wh/km</td></tr>`).join('');
  const samples = trips.length ? `<details class="ins-details"><summary>查看 ${trips.length} 次行程数据</summary><table><thead><tr><th scope="col">行程</th><th scope="col">气温</th><th scope="col">平均电耗</th></tr></thead><tbody>${sampleRows}</tbody></table></details>` : '';
  return insightSection('温度和电耗', `<div class="ins-temperature">
    <div class="ins-panel">${chart}<div class="ins-key"><span><i class="ins-swatch ins-state-sentry"></i>低于 5 °C</span><span><i class="ins-line-key"></i>每 5 °C 分组的加权电耗</span></div>${samples}</div>
    <div class="ins-side-cards"><div class="ins-panel"><h3>低温与温和天气对比</h3>
      <div class="ins-large${delta === null ? '' : ' ins-amber'}">${delta === null ? '暂无数据' : (delta >= 0 ? '+' : '') + fmt(delta, 1) + '%'}</div>
      <p>低于 5 °C 的 ${cold.length} 次行程，对比 15–25 °C 的 ${mild.length} 次行程。两组各按总用电除以总里程。</p></div>
      ${climateShareView(year)}
    </div></div>`, '只计 10 km 及以上行程');
}

function renderStats(root: HTMLElement): void {
  const allKeys = Object.keys(DATA.months).sort();
  const years = [...new Set(allKeys.map(k => k.slice(0,4)))].sort().reverse();
  const defaultYear = DATA.defaultMonth.slice(0,4);
  root.innerHTML = pageLead('月度统计', '', 'stats') + `<div class="wrap ins-body">
    <div class="ins-filters"><label for="stats-year">年份</label><select id="stats-year">${years.map(y =>
       `<option value="${esc(y)}"${y === defaultYear ? ' selected' : ''}>${esc(y)} 年</option>`).join('')}</select>
    <label for="stats-month">月份</label><select id="stats-month"></select></div>
    <div id="stats-summary" aria-live="polite"></div><div id="stats-year-report"></div></div>`;
  const year = root.querySelector<HTMLSelectElement>('#stats-year')!;
  const month = root.querySelector<HTMLSelectElement>('#stats-month')!;
  const summary = root.querySelector<HTMLElement>('#stats-summary')!;
  const annual = root.querySelector<HTMLElement>('#stats-year-report')!;
  const updateMonth = () => { summary.innerHTML = reportHighlight(month.value); };
  const updateYear = () => {
    const keys = allKeys.filter(k => k.startsWith(year.value + '-'));
    month.innerHTML = keys.map(k => `<option value="${esc(k)}">${Number(k.slice(5))} 月</option>`).join('');
    month.value = keys.includes(DATA.defaultMonth) ? DATA.defaultMonth : keys[keys.length - 1] ?? '';
    updateMonth();
    annual.innerHTML = reportDistanceChart(keys, year.value) + reportMonthlyTable(keys) + reportTemperature(year.value);
  };
  year.addEventListener('change', updateYear);
  month.addEventListener('change', updateMonth);
  updateYear();
}
