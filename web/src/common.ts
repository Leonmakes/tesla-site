function esc(value: unknown): string {
  return String(value).replace(/[&<>"']/g, ch => ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'}[ch]!));
}

function fmt(value: number, digits?: number): string {
  return value.toLocaleString('zh-CN', {
    minimumFractionDigits: digits ?? 0, maximumFractionDigits: digits ?? 2
  });
}

// All calendar labels use the reporting offset, including on devices outside China.
function localISO(iso: string): string {
  return new Date(Date.parse(iso) + 8 * 3600_000).toISOString();
}
function dateLabel(iso: string): string { return localISO(iso).slice(0, 10); }
function timeLabel(iso: string): string { return localISO(iso).slice(11, 16); }
function monthKey(iso: string): string { return localISO(iso).slice(0, 7); }

function metric(label: string, value: string, unit = ''): string {
  return '<div class="metric"><span class="metric-label">' + esc(label) +
    '</span><strong>' + esc(value) + (unit ? '<small>' + esc(unit) + '</small>' : '') + '</strong></div>';
}

function pageLead(title: string, description: string, kind: string, extra = ''): string {
  return `<section class="lead${kind === 'overview' ? ' lead-home' : ''}"><div class="wrap lead-inner"><div class="lead-text"><h1>${esc(title)}</h1>${
    description ? `<p>${esc(description)}</p>` : ''}</div><div class="lead-art" data-kind="${esc(kind)}" aria-hidden="true"></div>${extra}</div></section>`;
}

function sectionHead(title: string, href?: string, label?: string): string {
  return '<div class="section-head"><h2>' + esc(title) + '</h2>' + (href ? '<a href="' + esc(href) +
    '">' + esc(label) + ' <span aria-hidden="true">→</span></a>' : '') + '</div>';
}
