// One generic sedan, side view in a 440 × 134 box. Each skin builds it from its own material.
const CAR_BODY = 'M20 86C18 70 24 60 40 55C82 34 128 15 190 14C246 13 278 31 306 51C350 55 394 62 410 77C418 85 418 97 411 103L369 105A31 31 0 0 0 307 105L129 105A31 31 0 0 0 67 105L32 103C24 100 21 94 20 86Z';
const CAR_GLASS = 'M92 53C126 31 158 24 182 23L182 55ZM192 23C230 24 258 37 280 54L192 55Z';
const CAR_WHEELS = [98, 338];

function carTop(): string {
  return `<svg viewBox="0 0 62 128" aria-hidden="true"><g class="car-tyre"><rect x="3" y="20" width="7" height="20" rx="2"/><rect x="52" y="20" width="7" height="20" rx="2"/><rect x="3" y="88" width="7" height="20" rx="2"/><rect x="52" y="88" width="7" height="20" rx="2"/></g>
    <path class="car-shell" d="M12 14C18 3 44 3 50 14C54 30 54 98 50 114C44 126 18 126 12 114C8 98 8 30 12 14Z"/>
    <path class="car-glass" d="M15 42C22 34 40 34 47 42L44 54H18ZM18 96H44L47 106C38 111 24 111 15 106Z"/></svg>`;
}

function socBar(percent: number): string {
  return `<svg class="soc" viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true"><rect class="soc-bg" width="100" height="4"/><rect class="soc-fg" width="${percent}" height="4"/></svg>`;
}
