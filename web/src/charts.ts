// Charts draw at the width they actually get, so text and strokes keep one size.
const chartDraws = new Map<string, (width: number) => string>();
let chartNext = 0;

function chartSlot(draw: (width: number) => string): string {
  const id = String(++chartNext);
  chartDraws.set(id, draw);
  return `<div class="chart-slot" data-chart="${id}"></div>`;
}

function watchCharts(root: HTMLElement): void {
  const paint = (slot: HTMLElement) => {
    const width = Math.round(slot.clientWidth), draw = chartDraws.get(slot.dataset.chart!);
    if (!draw || width < 40 || slot.dataset.width === String(width)) return;
    slot.dataset.width = String(width);
    slot.innerHTML = draw(width);
  };
  const sizes = new ResizeObserver(entries => entries.forEach(e => paint(e.target as HTMLElement)));
  const scan = () => {
    const live = new Set<string>();
    root.querySelectorAll<HTMLElement>('[data-chart]').forEach(slot => {
      live.add(slot.dataset.chart!);
      if (!slot.dataset.width) { paint(slot); sizes.observe(slot); }
    });
    for (const id of chartDraws.keys()) if (!live.has(id)) chartDraws.delete(id);
  };
  new MutationObserver(scan).observe(root, {childList: true, subtree: true});
  scan();
}
