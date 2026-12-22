function renderAlerts(root: HTMLElement): void {
  const settings = DATA.records.alert_settings;
  const previews = [...DATA.records.alerts].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  const on = settings.rules.filter(rule => rule.enabled).length;
  const exceptions = settings.rules.filter(rule => rule.urgent).map(rule => rule.title).join('、');
  const rules = settings.rules.map(rule => {
    const example = previews.find(mail => mail.kind === rule.kind);
    return `<li><div><strong>${esc(rule.title)}</strong><p>${esc(rule.description)}</p>${example ? `<small>邮件主题 · ${esc(example.subject)}</small>` : ''}</div>
      <label class="ins-switch" title="演示设置只读"><input type="checkbox" role="switch" aria-label="${esc(rule.title)}" ${rule.enabled ? 'checked ' : ''}disabled><span aria-hidden="true"></span></label></li>`;
  }).join('');
  const history = previews.map((mail, i) => `<li><button type="button" class="ins-mail-link" data-mail="${i}" aria-pressed="${i === 0}" aria-controls="mail-preview">
      <span class="ins-mail-mark" aria-hidden="true"></span><span><strong>${esc(mail.subject)}</strong><small>${esc(dateLabel(mail.at))} ${esc(timeLabel(mail.at))}</small></span></button></li>`).join('');
  const settingsPane = `<div>${insightSection('提醒规则', `<ul class="ins-rules">${rules}</ul>`)}
    ${insightSection('安静时段', `<div class="ins-panel"><div class="ins-large">${esc(settings.quiet_start)} – ${esc(settings.quiet_end)}</div>
      <p>期间的提醒等结束后再发。${exceptions ? esc(exceptions) + '除外。' : ''}</p></div>`)}</div>`;
  const previewPane = `<div>${insightSection('发送邮箱', `<div class="ins-panel"><strong>${esc(settings.recipient)}</strong></div>`)}
    ${insightSection('邮件预览', '<article id="mail-preview" class="ins-mail" aria-live="polite"></article>')}
    ${insightSection('最近的提醒', history ? `<ul class="ins-mail-list">${history}</ul>` : '<p class="ins-empty">暂无记录</p>')}</div>`;
  root.innerHTML = pageLead('提醒', `${on} 项规则已开启`, 'alerts') +
    `<div class="wrap ins-body ins-alert-grid">${settingsPane}${previewPane}</div>`;
  const preview = root.querySelector<HTMLElement>('#mail-preview')!;
  function select(index: number): void {
    const mail = previews[index];
    if (!mail) {
      preview.innerHTML = '<p class="ins-empty">暂无邮件预览</p>';
      return;
    }
    root.querySelectorAll<HTMLButtonElement>('[data-mail]').forEach(b => b.setAttribute('aria-pressed', String(Number(b.dataset.mail) === index)));
    preview.innerHTML = `<header class="ins-envelope"><span>发件人 <b>${esc(settings.sender)}</b></span>
      <span>收件人 <b>${esc(mail.recipient)}</b></span><time datetime="${esc(mail.at)}">${esc(dateLabel(mail.at))} ${esc(timeLabel(mail.at))}</time></header>
      <div class="ins-letter"><h3>${esc(mail.subject)}</h3><p>${esc(mail.body)}</p></div>`;
  }
  root.querySelectorAll<HTMLButtonElement>('[data-mail]').forEach(b => b.addEventListener('click', () => select(Number(b.dataset.mail))));
  select(0);
}
