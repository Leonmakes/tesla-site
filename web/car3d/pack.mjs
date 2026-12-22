// Turns a downloaded .glb into the compact file the site ships.
//   node web/car3d/pack.mjs car.glb model-y-2025          pack it
//   node web/car3d/pack.mjs car.glb --list                show its materials first
// web/models/<id>.json says which materials are paint, glass and so on.
import { readFileSync, writeFileSync } from 'node:fs';
import { gzipSync } from 'node:zlib';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { MeshoptSimplifier } from 'meshoptimizer';
import { Matrix3, Matrix4, Quaternion, Vector3 } from 'three';

const [, , source, id] = process.argv;
if (!source || !id) throw new Error('usage: pack.mjs <file.glb> <model id | --list>');
const file = readFileSync(source);
if (file.readUInt32LE(0) !== 0x46546c67) throw new Error('not a .glb file');
const jsonSize = file.readUInt32LE(12);
const gltf = JSON.parse(file.subarray(20, 20 + jsonSize).toString('utf8'));
const bin = file.subarray(28 + jsonSize);
const needs = (gltf.extensionsRequired ?? []).filter(x => /draco|meshopt/i.test(x));
if (needs.length) throw new Error('compressed geometry is not supported: ' + needs);

const views = {5120: ['readInt8', 1, 127], 5121: ['readUInt8', 1, 255], 5122: ['readInt16LE', 2, 32767], 5123: ['readUInt16LE', 2, 65535], 5125: ['readUInt32LE', 4, 1], 5126: ['readFloatLE', 4, 1]};
function read(index) {
  const a = gltf.accessors[index], n = {SCALAR: 1, VEC2: 2, VEC3: 3, VEC4: 4}[a.type];
  const [method, size, unit] = views[a.componentType], out = new Float64Array(a.count * n);
  if (a.bufferView === undefined) return out;
  const v = gltf.bufferViews[a.bufferView], start = (v.byteOffset ?? 0) + (a.byteOffset ?? 0), stride = v.byteStride ?? size * n;
  for (let i = 0; i < a.count; i++) for (let k = 0; k < n; k++) out[i*n+k] = bin[method](start + i*stride + k*size) / (a.normalized ? unit : 1);
  return out;
}

const materials = gltf.materials ?? [{name: 'default'}];
const groups = materials.map(() => ({pos: [], nor: [], idx: []}));
function visit(nodeIndex, parent) {
  const node = gltf.nodes[nodeIndex];
  const local = node.matrix ? new Matrix4().fromArray(node.matrix) : new Matrix4().compose(
    new Vector3(...node.translation ?? [0,0,0]), new Quaternion(...node.rotation ?? [0,0,0,1]), new Vector3(...node.scale ?? [1,1,1]));
  const world = parent.clone().multiply(local), turn = new Matrix3().getNormalMatrix(world), flip = world.determinant() < 0;
  if (node.mesh !== undefined) for (const p of gltf.meshes[node.mesh].primitives) {
    if ((p.mode ?? 4) !== 4) continue;
    const g = groups[p.material ?? 0], base = g.pos.length / 3, pos = read(p.attributes.POSITION), v = new Vector3();
    const idx = p.indices === undefined ? Array.from({length: pos.length/3}, (_, i) => i) : read(p.indices);
    const nor = p.attributes.NORMAL === undefined ? null : read(p.attributes.NORMAL);
    if (!nor) throw new Error('mesh without normals: ' + gltf.meshes[node.mesh].name);
    for (let i = 0; i < pos.length; i += 3) {
      v.set(pos[i], pos[i+1], pos[i+2]).applyMatrix4(world); g.pos.push(v.x, v.y, v.z);
      v.set(nor[i], nor[i+1], nor[i+2]).applyMatrix3(turn).normalize(); g.nor.push(v.x, v.y, v.z);
    }
    for (let i = 0; i < idx.length; i += 3) g.idx.push(base+idx[i], base+idx[i+(flip?2:1)], base+idx[i+(flip?1:2)]);
  }
  for (const child of node.children ?? []) visit(child, world);
}
for (const n of gltf.scenes[gltf.scene ?? 0].nodes) visit(n, new Matrix4());

function box(list) {
  const lo = [Infinity,Infinity,Infinity], hi = [-Infinity,-Infinity,-Infinity];
  for (const g of list) for (let i = 0; i < g.pos.length; i++) { const k = i%3; if (g.pos[i] < lo[k]) lo[k] = g.pos[i]; if (g.pos[i] > hi[k]) hi[k] = g.pos[i]; }
  return [lo, hi];
}
if (id === '--list') {
  console.log(gltf.asset?.extras ?? '');
  materials.forEach((m, i) => {
    const p = m.pbrMetallicRoughness ?? {}, [lo, hi] = box([groups[i]]);
    console.log(JSON.stringify(m.name), 'faces', groups[i].idx.length/3, 'color', (p.baseColorFactor ?? [1,1,1,1]).map(x => +x.toFixed(2)).join(), 'metal', p.metallicFactor ?? 1, 'rough', p.roughnessFactor ?? 1,
      m.alphaMode ?? '', p.baseColorTexture ? 'texture' : '', 'box', lo.map(x => x.toFixed(2)).join(), '→', hi.map(x => x.toFixed(2)).join());
  });
  process.exit();
}

const models = join(dirname(dirname(fileURLToPath(import.meta.url))), 'models');
const recipe = JSON.parse(readFileSync(join(models, id + '.json'), 'utf8'));
await MeshoptSimplifier.ready;
const used = groups.map((g, i) => ({...g, material: materials[i]})).filter(g => g.idx.length && !(recipe.drop ?? []).includes(g.material.name));

// Nose along +x, ground at y = 0, and the real length in metres.
const yaw = new Matrix4().makeRotationY((recipe.turn ?? 0) * Math.PI / 180), v = new Vector3();
for (const g of used) for (const list of [g.pos, g.nor]) for (let i = 0; i < list.length; i += 3) {
  v.set(list[i], list[i+1], list[i+2]).applyMatrix4(yaw); list[i] = v.x; list[i+1] = v.y; list[i+2] = v.z;
}
const [lo, hi] = box(used), scale = recipe.length / (hi[0]-lo[0]), shift = [(lo[0]+hi[0])/2, lo[1], (lo[2]+hi[2])/2];
const total = used.reduce((n, g) => n + g.idx.length/3, 0);
const step = recipe.length / 2 / 32000, chunks = [], parts = [];
let offset = 0;
const push = array => { const b = Buffer.from(array.buffer, array.byteOffset, array.byteLength); const at = offset; chunks.push(b); offset += b.length; const pad = -offset & 3; if (pad) { chunks.push(Buffer.alloc(pad)); offset += pad; } return at; };
// Neighbouring values are close, so storing differences compresses far better.
const delta = (array, n) => { for (let i = array.length-1; i >= n; i--) array[i] -= array[i-n]; return array; };
for (const g of used) {
  const seen = new Map(), pos = [], nor = [], remap = new Uint32Array(g.pos.length/3);
  for (let i = 0; i < remap.length; i++) {
    const p = [0,1,2].map(k => Math.round((g.pos[i*3+k]-shift[k])*scale/step)), n = [0,1,2].map(k => Math.round(g.nor[i*3+k]*127)), key = p + '|' + n;
    if (!seen.has(key)) { seen.set(key, pos.length/3); pos.push(...p); nor.push(...n); }
    remap[i] = seen.get(key);
  }
  let idx = Uint32Array.from(g.idx, i => remap[i]);
  const {keep = 1, ...paint} = recipe.materials?.[g.material.name] ?? {};
  const wanted = Math.max(3, Math.round(idx.length/3*keep)*3);
  if (keep < 1) [idx] = MeshoptSimplifier.simplifyWithAttributes(idx, Float32Array.from(pos, x => x*step), 3, Float32Array.from(nor, x => x/127), 3, [.4,.4,.4], null, wanted, .004, []);
  const order = new Map(), outP = [], outN = [];
  const outI = Array.from(idx, i => { if (!order.has(i)) { order.set(i, order.size); for (let k = 0; k < 3; k++) { outP.push(pos[i*3+k]); outN.push(nor[i*3+k]); } } return order.get(i); });
  if (!outI.length) continue;
  const m = g.material, p = m.pbrMetallicRoughness ?? {}, look = {color: (p.baseColorFactor ?? [1,1,1,1]).slice(0,3), alpha: p.baseColorFactor?.[3] ?? 1, metal: p.metallicFactor ?? 1, rough: p.roughnessFactor ?? 1, ...paint};
  parts.push({name: m.name, ...look, vertices: outP.length/3, indices: outI.length,
    pos: push(delta(Int16Array.from(outP), 3)), nor: push(delta(Int8Array.from(outN), 3)), idx: push(delta(Int32Array.from(outI), 1))});
}
const head = Buffer.from(JSON.stringify({step, parts})), size = Buffer.alloc(4), pad = Buffer.alloc(-(head.length+4) & 3, 32);
size.writeUInt32LE(head.length + pad.length);
const packed = gzipSync(Buffer.concat([size, head, pad, ...chunks]), {level: 9});
writeFileSync(join(models, id + '.car'), packed);
console.log(id, 'faces', total, '→', parts.reduce((n, p) => n + p.indices/3, 0), 'size', (packed.length/1048576).toFixed(2) + ' MB', 'metres', [0,1,2].map(k => ((hi[k]-lo[k])*scale).toFixed(2)).join(' × '));
