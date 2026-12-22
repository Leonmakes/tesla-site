type Skin = 'pixel' | 'real' | 'island' | 'cake';
const skinChoices = ([
  ['pixel', '像素', '<rect width="18" height="18" rx="3" fill="#0b0c0d"/><path stroke="#efede6" stroke-width="2" stroke-dasharray="2 2" d="M3 6h12M3 10h12"/><path stroke="#68d99e" stroke-width="2" stroke-dasharray="2 2" d="M3 14h8"/>'],
  ['real', '写实', '<rect width="18" height="18" rx="4" fill="#fff"/><path fill="#5d6b78" d="M1.500 11.500Q2 8.500 5 7.500Q9 4.500 12 7.500Q16 8 16.500 11.500Z"/><circle cx="5" cy="11.800" r="1.900" fill="#16191b"/><circle cx="13" cy="11.800" r="1.900" fill="#16191b"/>'],
  ['island', '小岛', '<rect width="18" height="18" rx="6" fill="#a9dbe5"/><path fill="#b98a63" d="M5 12.500H13L10.500 15.500H7.500Z"/><rect x="2.500" y="10" width="13" height="3.400" rx="1.700" fill="#8fc27f"/><path stroke="#a9785a" stroke-width="1.200" d="M11.500 10V7"/><circle cx="11.500" cy="6" r="2.700" fill="#6fb074"/><path fill="#ee827c" d="M4 10V7.500L6.200 5.500 8.400 7.500V10Z"/>'],
  ['cake', '蛋糕', '<rect width="18" height="18" rx="6" fill="#ffd3d9"/><rect x="3" y="8" width="12" height="7" rx="1.800" fill="#f6dca9"/><path fill="#ef6f80" d="M3 11.400H15V12.800H3ZM3 9.500Q3 7.500 5 7.500H13Q15 7.500 15 9.500 13.500 11 12 9.700 10.500 11.200 9 9.700 7.500 11 6 9.700 4.500 10.800 3 9.500Z"/><path fill="#e8404f" d="M9 7.800C7 6.800 6.600 5 7.200 4.200H10.800C11.400 5 11 6.800 9 7.800Z"/><path fill="#5e9a58" d="M7 4.300L9 2.500 11 4.300Z"/>']
] as [Skin, string, string][]).filter(([id]) => id !== 'real' || Object.keys(CAR_MODELS).length > 0);

function currentSkin(): Skin {
  const value = document.documentElement.dataset.skin as Skin;
  return skinChoices.some(([id]) => id === value) ? value : 'pixel';
}

function skinIcon(art: string): string { return `<svg viewBox="0 0 18 18" aria-hidden="true">${art}</svg>`; }

interface Paint { id: string; name: string; color: string; metal: number }
declare function mountCar3D(host: HTMLElement, kind: string, model: string, percent: number, paint: Paint): Promise<void>;
declare function paintCar3D(paint: Paint): Promise<void>;
const paints: Paint[] = [
  {id: 'grey', name: '灰', color: '#4d565e', metal: .6}, {id: 'white', name: '白', color: '#f1f1ee', metal: .05},
  {id: 'silver', name: '银', color: '#b4b8bb', metal: .7}, {id: 'black', name: '黑', color: '#0d0e10', metal: .3},
  {id: 'blue', name: '蓝', color: '#17488f', metal: .5}, {id: 'red', name: '红', color: '#a3121d', metal: .4}
];
function currentPaint(): Paint {
  let id: string | null = null;
  try { id = localStorage.getItem('paint'); } catch { /* storage may be blocked */ }
  return paints.find(p => p.id === id) ?? paints[0];
}

function carOptions(art: HTMLElement): HTMLElement {
  const box = document.createElement('div'), cars = Object.entries(CAR_MODELS), keep = (key: string, value: string) => {
    try { localStorage.setItem(key, value); } catch { /* keep the choice for this page only */ }
  };
  let car = currentCar();
  box.className = 'car-options';
  box.innerHTML = (cars.length > 1 ? '<fieldset class="cars"><legend>车型</legend>' + cars.map(([id, info]) => `<label><input type="radio" name="car" value="${esc(id)}"${id === car ? ' checked' : ''}>${esc(info.name)}</label>`).join('') + '</fieldset>' : '') +
    '<fieldset class="paints"><legend>车漆颜色</legend>' + paints.map(p => `<label title="${p.name}"><input type="radio" name="paint" value="${p.id}" aria-label="${p.name}"${p === currentPaint() ? ' checked' : ''}><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="11" fill="${p.color}"/></svg></label>`).join('') + '</fieldset>';
  box.addEventListener('change', e => {
    const {name, value} = e.target as HTMLInputElement;
    if (name === 'car') { car = value; keep('car', car); void showCar(art, car); return; }
    keep('paint', value);
    void Promise.all(['car3d.js', 'car-' + car + '.js'].map(loadScript)).then(() => paintCar3D(paints.find(p => p.id === value)!));
  });
  return box;
}

function currentCar(): string {
  let id: string | null = null;
  try { id = localStorage.getItem('car'); } catch { /* storage may be blocked */ }
  return id && Object.hasOwn(CAR_MODELS, id) ? id : DATA.records.vehicle.model;
}

const carScripts: Record<string, Promise<void>> = {};
function loadScript(name: string): Promise<void> {
  return carScripts[name] ??= new Promise<void>((done, fail) => {
    const script = document.createElement('script');
    script.src = 'assets/' + name + '?v=' + BUILD; script.onload = () => done(); script.onerror = fail;
    document.head.append(script);
  });
}

// The 3D files are only fetched once someone opens the skin that uses them.
function showCar(box: HTMLElement, id: string): Promise<void> {
  const kind = box.dataset.kind!;
  box.innerHTML = `<div class="car3d" data-kind="${esc(kind)}"></div>`;
  const host = box.firstElementChild as HTMLElement;
  return Promise.all(['car3d.js', 'car-' + id + '.js'].map(loadScript)).then(() => {
    if (host.isConnected) return mountCar3D(host, kind, id, DATA.records.vehicle.soc_pct, currentPaint());
  });
}

function drawLeadArt(root: HTMLElement): void {
  const box = root.querySelector<HTMLElement>('.lead-art');
  if (!box) return;
  const kind = box.dataset.kind!, skin = currentSkin();
  root.querySelector('.car-options')?.remove();
  if (skin === 'real' && kind === 'overview') box.after(carOptions(box));
  if (skin === 'pixel') {
    box.innerHTML = `<canvas class="field" data-kind="${esc(kind)}"></canvas>`;
    drawField(box.firstElementChild as HTMLCanvasElement);
  } else if (skin === 'real') {
    void showCar(box, currentCar());
  } else {
    const [width, height] = kind !== 'overview' ? [802, 480] : skin === 'island' ? [1358, 1050] : [1386, 1200];
    box.innerHTML = `<img src="assets/art-${skin}-${esc(kind)}.webp?v=${BUILD}" width="${width}" height="${height}" alt="">`;
  }
}

function mountSkins(root: HTMLElement): void {
  const host = document.querySelector<HTMLElement>('.skins')!;
  host.innerHTML = `<button type="button" class="skin-open" aria-expanded="false" aria-label="切换外观"></button><fieldset><legend>外观</legend>${
    skinChoices.map(([id, name, art]) => `<label><input type="radio" name="skin" value="${id}"${id === currentSkin() ? ' checked' : ''}>${skinIcon(art)}<span>${name}</span></label>`).join('')}</fieldset>`;
  const open = host.querySelector<HTMLButtonElement>('.skin-open')!;
  const icon = () => { open.innerHTML = skinIcon(skinChoices.find(([id]) => id === currentSkin())![2]); };
  const show = (on: boolean) => { host.classList.toggle('open', on); open.setAttribute('aria-expanded', String(on)); };
  icon();
  open.addEventListener('click', () => {
    show(!host.classList.contains('open'));
    if (host.classList.contains('open')) host.querySelector<HTMLInputElement>(':checked')!.focus();
  });
  host.addEventListener('keydown', e => { if (e.key === 'Escape' && host.classList.contains('open')) { show(false); open.focus(); } });
  document.addEventListener('click', e => { if (!host.contains(e.target as Node)) show(false); });
  host.addEventListener('change', e => {
    const skin = (e.target as HTMLInputElement).value;
    try { localStorage.setItem('skin', skin); } catch { /* keep the choice for this page only */ }
    const apply = () => { document.documentElement.dataset.skin = skin; drawLeadArt(root); icon(); };
    const page = document as Document & {startViewTransition?: (run: () => void) => unknown};
    if (page.startViewTransition && !matchMedia('(prefers-reduced-motion: reduce)').matches) page.startViewTransition(apply);
    else apply();
  });
}
