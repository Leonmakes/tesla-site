function driveChargePeak(c: DemoCharge): number | null {
  return c.samples.length ? Math.max(...c.samples.map(p=>p.power_kw)) : null;
}

function driveChargeDetails(node:HTMLElement, charge:DemoCharge):void {
  const bill=DATA.chargeCosts[charge.id];
  const peak=driveChargePeak(charge), power=charge.samples.map(p=>({at:p.at,value:p.power_kw}));
  const soc=charge.samples.map(p=>({at:p.at,value:p.soc_pct}));
  const price=charge.rate_fen_per_kwh;
  const billName=bill.kind==='paid'?'实付':bill.kind==='estimated'?'按单价估算':'未定价';
  const chart=power.length ? driveLinePlot([
    {segments:[power],name:'充电功率',unit:'kW',low:0,high:Math.max(5,Math.ceil((peak ?? 0)/5)*5)},
    {segments:[soc],name:'电量',unit:'%',low:0,high:100,secondary:true}
  ],charge.start,charge.end,'充电功率与电量随时间的变化') : '<p class="drive-empty">暂无采样</p>';
  const entry=(label:string,value:string)=>`<div><dt>${label}</dt><dd>${value}</dd></div>`;
  node.innerHTML=`<div class="drive-section-title"><h2>${esc(charge.place)} · ${charge.kind==='home'?'家充':'公共桩'}</h2><time datetime="${esc(charge.start)}">${dateLabel(charge.start)}</time></div>
    <div class="drive-charge-grid"><section aria-label="功率曲线"><h3 class="drive-chart-title">充电功率和电量</h3>${chart}</section>
    <section class="drive-charge-facts" aria-label="单次充电明细"><dl>
    ${entry('电量变化',`${charge.start_soc_pct}% → ${charge.end_soc_pct}%`)}
    ${entry('充入电量',`${fmt(charge.energy_wh/1000)} kWh`)}
    ${entry('最高功率',peak===null?'暂无数据':`${fmt(peak)} kW`)}
    ${entry('单价快照',price===null?'未填写':`¥${fmt(price/100,2)} / kWh`)}
    ${entry(billName,bill.fen===null?'—':`¥${fmt(bill.fen/100,2)}`)}</dl></section></div>`;
}

function renderCharging(root:HTMLElement):void {
  const records=DATA.records;
  const linked=records.charges.find(c=>c.id===new URLSearchParams(location.search).get('id'));
  const month=linked?monthKey(linked.start):DATA.defaultMonth;
  let selected=linked?.id;
  root.innerHTML=pageLead('充电','','charging')+
    `<div class="wrap drive-content"><div class="drive-toolbar"><label>月份 <select id="charge-month">${driveMonthOptions(month)}</select></label></div>
    <div id="charge-summary" class="drive-stats" aria-live="polite"></div>
    <p class="drive-prices">家充 ¥${fmt(records.pricing.home_fen_per_kwh/100,2)} / kWh · 公共桩 ¥${fmt(records.pricing.public_fen_per_kwh/100,2)} / kWh · 有实付的按实付算</p>
    <div id="charge-list"></div><section aria-label="充电详情" id="charge-detail"></section></div>`;
  const pickMonth=root.querySelector<HTMLSelectElement>('#charge-month')!;
  const list=root.querySelector<HTMLElement>('#charge-list')!;
  const detail=root.querySelector<HTMLElement>('#charge-detail')!;
  function paint() {
    const summary=DATA.months[pickMonth.value];
    root.querySelector<HTMLElement>('#charge-summary')!.innerHTML=
      metric('充电次数',String(summary.ChargeCount),'次')+metric('充入电量',fmt(summary.ChargedWh/1000),'kWh')+
      metric('实付费用',fmt(summary.PaidFen/100,2),'元')+metric('估算费用',fmt(summary.EstimatedFen/100,2),'元')+
      metric(summary.UnpricedCharges?'已知费用小计':'合计费用',fmt(summary.KnownCostFen/100,2),'元');
    const rows=records.charges.filter(c=>monthKey(c.start)===pickMonth.value)
      .sort((a,b)=>Date.parse(b.start)-Date.parse(a.start));
    const active=rows.find(c=>c.id===selected) ?? rows[0];
    selected=active?.id;
    if(!active){
      list.innerHTML='<p class="drive-empty">本月暂无充电记录。</p>';
      detail.replaceChildren();
      return;
    }
    list.innerHTML=`<div class="drive-charge-table" tabindex="0" role="region" aria-label="充电记录，可横向滚动"><table>
      <thead><tr><th scope="col">地点 / 开始时间</th><th scope="col">方式</th><th scope="col">电量</th><th scope="col">充入</th>
      <th scope="col">用时</th><th scope="col">最高功率</th><th scope="col">费用</th></tr></thead>
      <tbody>${rows.map(c=>{
        const cost=DATA.chargeCosts[c.id],peak=driveChargePeak(c);
        return `<tr class="${c.id===selected?'is-selected':''}"><th scope="row"><button type="button" data-charge="${esc(c.id)}" aria-controls="charge-detail" aria-pressed="${c.id===selected}">
        <strong>${esc(c.place)}</strong><small>${dateLabel(c.start)} · ${timeLabel(c.start)}</small></button></th>
        <td>${c.kind==='home'?'家充':'公共桩'}</td><td>${c.start_soc_pct}% → ${c.end_soc_pct}%</td><td class="drive-energy">${fmt(c.energy_wh/1000)} kWh</td>
        <td>${driveDuration(c.start,c.end)} 分</td><td>${peak===null?'—':fmt(peak)+' kW'}</td>
        <td>${cost.fen===null?'未定价':'¥'+fmt(cost.fen/100,2)}<small>${cost.kind==='paid'?'实付':cost.kind==='estimated'?'估算':''}</small></td></tr>`;
      }).join('')}</tbody></table></div>`;
    driveChargeDetails(detail,active);
  }
  pickMonth.addEventListener('change',()=>{selected=undefined;paint();});
  list.addEventListener('click',event=>{
    const row=(event.target as Element).closest('tbody tr');
    if(!row) return;
    const button=row.querySelector<HTMLButtonElement>('button[data-charge]')!;
    selected=button.dataset.charge;
    const active=records.charges.find(c=>c.id===selected);
    if(!active) return;
    for (const other of list.querySelectorAll<HTMLTableRowElement>('tbody tr')){
      other.classList.toggle('is-selected',other===row);
      other.querySelector('button')!.setAttribute('aria-pressed',String(other===row));
    }
    driveChargeDetails(detail,active);
  });
  paint();
}
