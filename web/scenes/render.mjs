// Builds dist/scenes/index.html. Open it in a browser with a GPU and save each picture into web/art/.
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));
const output = join(here, '..', '..', 'dist', 'scenes');
mkdirSync(output, { recursive: true });
await build({ entryPoints: [join(here, 'scenes.js')], outfile: join(output, 'scenes.js'), bundle: true, format: 'iife', target: 'es2022' });
writeFileSync(join(output, 'index.html'), `<!doctype html><meta charset="utf-8"><title>scenes</title><script src="scenes.js"></script><script>
(async () => {
  for (const name of sceneNames) {
    const link = document.createElement('a'), image = new Image(), canvas = document.createElement('canvas');
    image.src = render(name);
    await image.decode();
    canvas.width = image.width; canvas.height = image.height;
    canvas.getContext('2d').drawImage(image, 0, 0);
    link.href = canvas.toDataURL('image/webp', .88);
    link.download = name + '.webp';
    link.append(image, name);
    document.body.append(link);
    await new Promise(done => setTimeout(done));
  }
})();
</script>`);
console.log('Open ' + join(output, 'index.html'));
