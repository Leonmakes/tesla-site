document.addEventListener('DOMContentLoaded', () => {
  const root = document.querySelector<HTMLElement>('#content')!;
  const pages: Record<string, (root: HTMLElement) => void> = {
    index: root => renderOverview(root), mobile: root => renderOverview(root),
    trips: renderTrips, map: renderMap, charging: renderCharging, battery: renderBattery,
    stats: renderStats, alerts: renderAlerts, about: renderAbout, login: renderLogin
  };
  pages[document.body.dataset.page!](root);
  watchCharts(root);
  // A file copy keeps its offline login preview. The Go site's public pages
  // only navigate to the protected entry point when the visitor selects it.
  if ((location.protocol === 'https:' || location.protocol === 'http:') && location.pathname.startsWith('/demo/')) {
    const entry = document.querySelector<HTMLAnchorElement>('.login-link')!;
    entry.href = document.body.dataset.page === 'mobile' ? '/owner/mobile' : '/login';
    entry.textContent = '车主入口';
  }
  const nav = document.querySelector<HTMLElement>('.nav-row')!;
  const current = nav.querySelector<HTMLElement>('[aria-current="page"]');
  if (current && current.getBoundingClientRect().right > nav.getBoundingClientRect().right) {
    nav.scrollLeft += current.getBoundingClientRect().right - nav.getBoundingClientRect().right + 16;
  }
  mountSkins(root);
  drawLeadArt(root);
});
