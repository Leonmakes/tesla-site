import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { build as bundle } from 'esbuild';

const web = dirname(fileURLToPath(import.meta.url));
const root = dirname(web);
const output = join(root, 'dist', 'demo');
const assets = join(output, 'assets');
mkdirSync(assets, { recursive: true });

const data = execFileSync('go', ['run', './cmd/demo-data'], { cwd: root, encoding: 'utf8' });
const compiler = join(web, 'node_modules', 'typescript', 'bin', 'tsc');
execFileSync(process.execPath, [compiler, '--project', join(web, 'tsconfig.json')], { stdio: 'inherit' });
const records = JSON.parse(data), model = records.records.vehicle.model;
if (!/^[a-z0-9-]+$/.test(model)) throw new Error('bad vehicle.model: ' + model);

// 写实 needs a packed 3D model of this very car. Without one the skin is left out.
// Any other packed cars can be picked in the demo.
const models = join(web, 'models'), cars = {};
for (const name of readdirSync(assets)) if (/^car-.*\.js$/.test(name) || name === 'car3d.js') rmSync(join(assets, name));
const hasCar = existsSync(join(models, model + '.car'));
if (hasCar) {
  const only = process.env.SITE_CARS?.split(',');
  const ids = readdirSync(models).filter(name => name.endsWith('.car')).map(name => name.slice(0, -4)).filter(id => !only || only.includes(id));
  if (!ids.includes(model)) throw new Error('SITE_CARS must include ' + model);
  for (const id of ids.sort((a, b) => (b === model) - (a === model) || a.localeCompare(b))) {
    const { name, title, author, source, license } = JSON.parse(readFileSync(join(models, id + '.json'), 'utf8'));
    if (!name || !title || !author || !/^https:\/\//.test(source) || !license) throw new Error(id + '.json must name name, title, author, source and license');
    cars[id] = { name, title, author, source, license };
    writeFileSync(join(assets, 'car-' + id + '.js'), '(window.CAR_FILES ??= {})[' + JSON.stringify(id) + '] = "' + readFileSync(join(models, id + '.car')).toString('base64') + '";\n');
  }
  await bundle({ entryPoints: [join(web, 'car3d', 'view.js')], outfile: join(assets, 'car3d.js'), bundle: true, minify: true, format: 'iife', target: 'es2022', legalComments: 'eof' });
} else {
  console.warn('No web/models/' + model + '.car: building without the 写实 skin.');
}
writeFileSync(join(assets, 'data.js'), 'const DATA = ' + JSON.stringify(records) + ';\nconst CAR_MODELS = ' + JSON.stringify(cars) + ';\n');
writeFileSync(join(assets, 'theme.js'), readFileSync(join(web, 'theme.js'), 'utf8').replace(hasCar ? '' : "'real', ", ''));
for (const file of ['styles.css', 'driving.css', 'insights.css', 'mark.svg']) {
  copyFileSync(join(web, file), join(assets, file));
}

// Pictures rendered from web/scenes/scenes.js.
for (const name of readdirSync(assets)) if (/^art-.*\.webp$/.test(name)) rmSync(join(assets, name));
for (const name of readdirSync(join(web, 'art'))) copyFileSync(join(web, 'art', name), join(assets, 'art-' + name));

// One file per skin, plus toy.css for what two of them share; add yours to this list, to theme.js and to src/skins.ts.
const skins = ['real', 'toy', 'island', 'cake'];
writeFileSync(join(assets, 'themes.css'), skins.map(name => readFileSync(join(web, 'themes', name + '.css'), 'utf8')).join('\n'));

// A new build gets new asset addresses, so a browser never mixes old and new files.
const hash = createHash('sha256');
for (const name of readdirSync(assets).sort()) hash.update(name).update(readFileSync(join(assets, name)));
const version = hash.digest('hex').slice(0, 10);
writeFileSync(join(assets, 'data.js'), readFileSync(join(assets, 'data.js'), 'utf8') + 'const BUILD = ' + JSON.stringify(version) + ';\n');

// Optional footer links for a public deployment.
const html = text => text.replace(/[&<>"]/g, ch => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;'}[ch]));
const home = process.env.SITE_HOME_URL, icp = process.env.SITE_ICP;
if (home && !/^https:\/\//.test(home)) throw new Error('SITE_HOME_URL must start with https://');
const footStart = home ? '<a href="' + html(home) + '">← 返回主页</a>' : '<span>个人车辆记录 · 独立项目</span>';
const footEnd = icp ? '<a href="https://beian.miit.gov.cn/" rel="noopener">' + html(icp) + '</a>' : '';

const pages = {
  index: '概览', trips: '行程', map: '足迹', charging: '充电', battery: '电池',
  stats: '月度统计', alerts: '提醒', about: '关于', login: '登录', mobile: '手机概览'
};
const navPages = Object.keys(pages).filter(key => key !== 'login' && key !== 'mobile');
const template = readFileSync(join(web, 'page.html'), 'utf8');
for (const [key, title] of Object.entries(pages)) {
  const nav = navPages.map(id => {
    const current = id === key || (key === 'mobile' && id === 'index');
    return '<a href="' + id + '.html"' + (current ? ' aria-current="page"' : '') + '>' + pages[id] + '</a>';
  }).join('\n');
  const page = template.replaceAll('{{page}}', key).replaceAll('{{title}}', title).replace('{{nav}}', nav)
    .replace(/(assets\/[\w-]+\.(?:css|js))"/g, '$1?v=' + version + '"')
    .replace('{{foot-start}}', () => footStart).replace('{{foot-end}}', () => footEnd);
  writeFileSync(join(output, key + '.html'), page);
}
console.log('Built ' + Object.keys(pages).length + ' offline pages in ' + output);
