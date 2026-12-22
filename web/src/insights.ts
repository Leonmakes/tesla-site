type InsightPoint = {x: number; y: number; label?: string; highlight?: boolean};

function insightSection(title: string, content: string, note = ''): string {
  return `<section class="ins-section"><div class="ins-heading"><h2>${esc(title)}</h2>${note ? `<span>${esc(note)}</span>` : ''}</div>${content}</section>`;
}

function insightChart(points: InsightPoint[], line: InsightPoint[], xTicks: number[],
  xLabel: (x: number) => string, yUnit: string, name: string): string {
  if (!points.length) return '<p class="ins-empty">暂无数据</p>';
  const all = [...points, ...line];
  const xMin = Math.min(...xTicks), xMax = Math.max(...xTicks);
  const low = Math.min(...all.map(p => p.y)), high = Math.max(...all.map(p => p.y));
  const step = Math.max(1, Math.ceil((high - low) / 3));
  const floor = Math.floor(low / step) * step - step;
  const ceil = Math.ceil(high / step) * step + step;
  return chartSlot(W => {
  const right = W - 8;
  const x = (v: number) => 44 + (xMax === xMin ? 0.5 : (v - xMin) / (xMax - xMin)) * (right - 44);
  const y = (v: number) => 190 - (v - floor) / (ceil - floor) * 160;
  const grid = [floor, (floor + ceil) / 2, ceil].map(v =>
    `<line x1="44" x2="${right}" y1="${y(v)}" y2="${y(v)}" class="ins-grid"/><text x="36" y="${y(v) + 4}" text-anchor="end">${esc(fmt(v, v % 1 ? 1 : 0))}</text>`).join('');
  const labels = xTicks.map((v, i) => `<text x="${x(v)}" y="220" text-anchor="${i === 0 ? 'start' : i === xTicks.length - 1 ? 'end' : 'middle'}">${esc(xLabel(v))}</text>`).join('');
  const path = line.length > 1 ? `<polyline class="ins-line" points="${line.map(p => `${x(p.x)},${y(p.y)}`).join(' ')}"/>` : '';
  const dots = points.map(p => `<circle cx="${x(p.x)}" cy="${y(p.y)}" r="4" class="${p.highlight ? 'ins-dot-hot' : 'ins-dot'}"><title>${esc(p.label ?? '')}</title></circle>`).join('');
  return `<svg class="ins-graph" width="${W}" height="235" viewBox="0 0 ${W} 235" role="img" aria-label="${esc(name)}"><text x="0" y="16">${esc(yUnit)}</text>${grid}${labels}${path}${dots}</svg>`;
  });
}

const insightDayMs = 86400000;
const insightOffsetMs = 8 * 3600000;
const insightMidnight = (t: number): number => Math.floor((t + insightOffsetMs) / insightDayMs) * insightDayMs - insightOffsetMs;
const insightLocalDay = (t: number): string => new Date(t + insightOffsetMs).toISOString().slice(0, 10);

function rangeTrendView(): string {
  const data = DATA.rangeTrend.slice().sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  if (!data.length) return insightSection('满电续航趋势', '<p class="ins-empty">暂无数据，等待有效充电样本。</p>');
  const points = data.map(s => ({x: Date.parse(s.at), y: s.full_km, label: `${dateLabel(s.at)} · ${fmt(s.full_km, 1)} km`}));
  const smoothed = data.map(s => ({x: Date.parse(s.at), y: s.average_30d_km}));
  const first = points[0].x, last = points[points.length - 1].x;
  const ticks = first === last ? [first] : [first, (first + last) / 2, last];
  const chart = insightChart(points, smoothed, ticks, v => insightLocalDay(v).slice(2).replace(/-/g, '.'), 'km', '各次充电的满电续航估算与此前30天样本均值');
  const rows = data.map(p => `<tr><th scope="row">${esc(dateLabel(p.at))}</th><td>${fmt(p.full_km, 1)} km</td><td>${fmt(p.average_30d_km, 1)} km</td></tr>`).join('');
  return insightSection('满电续航趋势', `<div class="ins-panel">${chart}
    <div class="ins-key"><span><i class="ins-line-key"></i>30 天移动平均</span><span><i class="ins-dot-key"></i>单次充电推算</span></div>
    <details class="ins-details"><summary>查看续航样本</summary>
    <div class="ins-scroll" tabindex="0" role="region" aria-label="续航样本表"><table><thead><tr><th scope="col">充电结束</th><th scope="col">单次估算</th><th scope="col">30 天平均</th></tr></thead><tbody>${rows}</tbody></table></div></details></div>`);
}

function parkingView(): string {
  const stays = [...DATA.records.parking].sort((a, b) => Date.parse(b.end) - Date.parse(a.end));
  let totalHours = 0, totalDrop = 0;
  const rows = stays.map(stay => {
    const hours = (Date.parse(stay.end) - Date.parse(stay.start)) / 3600000;
    const drop = stay.start_soc_pct - stay.end_soc_pct;
    totalHours += hours;
    totalDrop += drop;
    const perDay = hours > 0 ? 24 * drop / hours : null;
    return `<tr><th scope="row"><span>${esc(dateLabel(stay.start))} ${esc(timeLabel(stay.start))}</span><small>至 ${esc(dateLabel(stay.end))} ${esc(timeLabel(stay.end))}</small></th>
      <td>${esc(stay.place)}</td><td>${fmt(hours, 1)} 小时</td><td>${stay.start_soc_pct}% → ${stay.end_soc_pct}%</td>
      <td class="${perDay !== null && perDay > 2 ? 'ins-amber' : ''}">${perDay === null ? '—' : fmt(perDay, 2) + '%'}</td></tr>`;
  }).join('');
  return insightSection('停车掉电', `<div class="ins-scroll" tabindex="0" role="region" aria-label="停车掉电表，可横向滚动"><table>
    <thead><tr><th scope="col">停车时段</th><th scope="col">地点</th><th scope="col">时长</th><th scope="col">电量</th><th scope="col">日均掉电</th></tr></thead>
    <tbody>${rows || '<tr><td colspan="5">暂无数据</td></tr>'}</tbody></table></div>`, totalHours ? `平均 ${fmt(totalDrop * 24 / totalHours, 2)}% / 天` : '');
}

const insightStates = {
  driving: '行驶', charging: '充电', sentry: '哨兵', awake: '醒着未动', sleep: '睡眠', unknown: '未知'
} as const;

function timelineView(): string {
  const spans = DATA.records.timeline;
  if (!spans.length) return insightSection('状态时间线', '<p class="ins-empty">暂无数据</p>');
  const last = Math.max(...spans.map(s => Date.parse(s.end)));
  const afterLastDay = insightMidnight(last - 1) + insightDayMs;
  const days = Array.from({length: 7}, (_, i) => afterLastDay - (7 - i) * insightDayMs);
  const rows = days.map(begin => {
    const end = begin + insightDayMs;
    const slices = spans.filter(s => Date.parse(s.start) < end && Date.parse(s.end) > begin).map(s => ({
      state: s.state, start: Math.max(begin, Date.parse(s.start)), end: Math.min(end, Date.parse(s.end))
    })).sort((a,b) => a.start - b.start);
    const day = insightLocalDay(begin);
    const loss = DATA.parkingLossByDay[day];
    const bars = slices.map(s => {
      const left = (s.start - begin) / 60000, minutes = (s.end - s.start) / 60000;
      return `<rect x="${left}" y="0" width="${minutes}" height="16" class="ins-state-${s.state}"><title>${esc(insightStates[s.state])} · ${fmt(minutes)} 分钟</title></rect>`;
    }).join('');
    const entries = slices.map(s => `<li><span>${timeLabel(new Date(s.start).toISOString())}–${s.end === end ? '24:00' : timeLabel(new Date(s.end).toISOString())}</span> ${esc(insightStates[s.state])}</li>`).join('');
    return `<details class="ins-day"><summary><span class="ins-day-date">${day.slice(5)}</span><svg viewBox="0 0 1440 16" preserveAspectRatio="none" aria-hidden="true">${bars}</svg><span class="ins-daily-drop">${loss == null ? '暂无数据' : fmt(loss) + ' 点'}</span><span class="ins-day-icon" aria-hidden="true">＋</span></summary>
      <ul aria-label="${day}状态明细">${entries || '<li>全天状态未知</li>'}</ul></details>`;
  }).join('');
  const legend = (Object.keys(insightStates) as (keyof typeof insightStates)[]).map(k =>
    `<span><i class="ins-swatch ins-state-${k}"></i>${insightStates[k]}</span>`).join('');
  return insightSection('状态时间线', `<div class="ins-panel"><div class="ins-time-head"><div class="ins-hours"><span>00</span><span>06</span><span>12</span><span>18</span><span>24 时</span></div><span>停车掉电</span></div>
    <div class="ins-timeline">${rows}</div><div class="ins-key">${legend}</div><p class="ins-foot">掉电单位为 SOC 百分点，停车时段缺少边界读数的日期显示“暂无数据”。</p></div>`, `${insightLocalDay(days[0])} 至 ${insightLocalDay(days[6])}`);
}

function renderBattery(root: HTMLElement): void {
  const month = DATA.months[DATA.defaultMonth];
  const cap = month.Capacity;
  const latest = DATA.rangeTrend[DATA.rangeTrend.length - 1];
  const estimate = cap.KWh === null ? '暂无数据' : fmt(cap.KWh, 2) + ' kWh';
  const capacity = insightSection('容量估算', `<div class="ins-panel ins-estimate">
    <div class="ins-large">${esc(estimate)}</div>
    <p>${esc(DATA.defaultMonth)} · ${cap.Samples} 笔合格样本</p>
    <p>充入总量 ÷ 合计 SOC 增幅。每笔增幅至少 20 个百分点，月内至少需 3 笔。</p>
    ${cap.IncludesACInput ? '<p class="ins-amber">含交流充电损耗，偏高</p>' : ''}
    <p>交付基线：暂无数据</p></div>`);
  root.innerHTML = pageLead('电池', latest ? `估算满电续航 ${fmt(latest.full_km, 1)} km` : '满电续航暂无数据', 'battery') +
    `<div class="wrap ins-body">${rangeTrendView()}<div class="ins-battery-pair">${capacity}${parkingView()}</div>${timelineView()}</div>`;
}
