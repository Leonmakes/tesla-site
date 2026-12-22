// The 写实 skin's car. Loaded on demand; draws only when something changes.
import {
  ACESFilmicToneMapping, BackSide, BoxGeometry, BufferAttribute, BufferGeometry, CanvasTexture, Color, DoubleSide, Group, Mesh,
  MeshBasicMaterial, MeshPhysicalMaterial, MeshStandardMaterial, PerspectiveCamera, PlaneGeometry, PMREMGenerator, Scene, Vector3, WebGLRenderer
} from 'three';

const undo = (array, n) => { for (let i = n; i < array.length; i++) array[i] += array[i-n]; return array; };

async function unpack(text) {
  const raw = Uint8Array.from(atob(text), c => c.charCodeAt(0));
  const buffer = await new Response(new Blob([raw]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
  const size = new DataView(buffer).getUint32(0, true), base = 4 + size;
  const {step, parts} = JSON.parse(new TextDecoder().decode(new Uint8Array(buffer, 4, size)));
  const car = new Group();
  for (const p of parts) {
    const points = undo(new Int16Array(buffer, base + p.pos, p.vertices*3), 3), shape = new BufferGeometry();
    shape.setAttribute('position', new BufferAttribute(Float32Array.from(points, x => x*step), 3));
    shape.setAttribute('normal', new BufferAttribute(undo(new Int8Array(buffer, base + p.nor, p.vertices*3), 3), 3, true));
    shape.setIndex(new BufferAttribute(new Uint32Array(undo(new Int32Array(buffer, base + p.idx, p.indices), 1)), 1));
    const color = new Color().setRGB(...p.color);
    let look;
    if (p.role === 'paint') look = new MeshPhysicalMaterial({color, metalness: p.metal, roughness: p.rough, clearcoat: 1, clearcoatRoughness: .03});
    else if (p.role === 'glass') look = new MeshPhysicalMaterial({color, metalness: 0, roughness: .03, transparent: true, opacity: p.alpha, clearcoat: 1, clearcoatRoughness: 0, depthWrite: false});
    else look = new MeshStandardMaterial({color, metalness: p.metal, roughness: p.rough, transparent: p.alpha < 1, opacity: p.alpha});
    if (p.role === 'light') { look.emissive = color.clone(); look.emissiveIntensity = p.glow ?? 1; }
    if (p.role !== 'glass') look.side = DoubleSide;
    const mesh = new Mesh(shape, look);
    mesh.renderOrder = p.role === 'glass' ? 2 : 0;
    mesh.userData.role = p.role;
    car.add(mesh);
  }
  return car;
}

// A white studio: one long softbox overhead, strips at the sides, a pale floor.
function studioLight(renderer) {
  const room = new Scene();
  const wall = new Mesh(new BoxGeometry(30, 12, 30), new MeshBasicMaterial({color: new Color(.42, .44, .47), side: BackSide}));
  wall.position.y = 5; room.add(wall);
  const lamp = (w, h, power, x, y, z) => {
    const m = new Mesh(new PlaneGeometry(w, h), new MeshBasicMaterial({color: new Color(power, power, power), side: DoubleSide}));
    m.position.set(x, y, z); m.lookAt(0, .6, 0); room.add(m);
  };
  lamp(13, 4.5, 7, 0, 9, 0); lamp(16, 1.3, 5, 0, 4.2, 11); lamp(16, 1.3, 4, 0, 4.2, -11); lamp(5, 2.4, 4, 12, 4, 0); lamp(5, 2, 3, -12, 4, 0);
  const floor = new Mesh(new PlaneGeometry(30, 30), new MeshBasicMaterial({color: new Color(.55, .56, .58)}));
  floor.rotation.x = -Math.PI/2; floor.position.y = -.95; room.add(floor);
  const pmrem = new PMREMGenerator(renderer), map = pmrem.fromScene(room, .015).texture;
  pmrem.dispose();
  return map;
}

function groundShadow() {
  const c = document.createElement('canvas'), dot = 68, w = c.width = 8*dot, h = c.height = 5*dot;
  const g = c.getContext('2d');
  for (const [long, wide, blur, dark] of [[4.5, 1.9, 60, .42], [4.3, 1.7, 16, .5], [4.1, 1.6, 6, .45]]) {
    g.shadowColor = 'rgba(14,15,17,' + dark + ')'; g.shadowBlur = blur; g.shadowOffsetX = 2000;
    g.beginPath(); g.roundRect((w-long*dot)/2-2000, (h-wide*dot)/2, long*dot, wide*dot, 36); g.fill();
  }
  const m = new Mesh(new PlaneGeometry(8, 5), new MeshBasicMaterial({map: new CanvasTexture(c), transparent: true, depthWrite: false, toneMapped: false}));
  m.rotation.x = -Math.PI/2; m.position.y = .004; m.renderOrder = -1;
  return m;
}

// Charge shown where the pack really sits: a slab under the cabin floor.
function batteryPack(percent) {
  const pack = new Group(), columns = 12;
  for (let i = 0; i < columns; i++) for (let j = 0; j < 4; j++) {
    const on = (i + .5)/columns*100 <= percent;
    const cell = new Mesh(new BoxGeometry(.155, .1, .3), new MeshStandardMaterial({color: on ? 0x27c26b : 0x9aa3a9, emissive: on ? 0x10a552 : 0, emissiveIntensity: .7, roughness: .45}));
    cell.position.set(-.98 + i*.178, .27, -.51 + j*.34); pack.add(cell);
  }
  return pack;
}

// yaw 0 is the driver's side; each page frames the same car its own way.
const shots = {
  overview: {yaw: 36, pitch: 9, width: 5, at: [0, .68, 0]},
  trips: {yaw: 0, pitch: 3, width: 5.2, at: [0, .74, 0]}, map: {yaw: 0, pitch: 80, width: 5.4, at: [0, .7, 0]},
  charging: {yaw: -142, pitch: 13, width: 4.7, tall: 1.2, at: [0, .6, 0]}, battery: {yaw: 24, pitch: 20, width: 5.5, tall: 1.2, at: [0, .55, 0]},
  stats: {yaw: 180, pitch: 5, width: 5.2, at: [0, .74, 0]}, alerts: {yaw: 74, pitch: 7, width: 3.1, at: [1.2, .75, 0]},
  about: {yaw: -36, pitch: 9, width: 5, tall: 1.12, at: [0, .62, 0]}, login: {yaw: 62, pitch: 6, width: 3.4, at: [.9, .8, 0]}
};
let model, source, redraw = () => {};

function coat(car, paint) {
  car.traverse(m => { if (m.userData.role === 'paint') { m.material.color.set(paint.color); m.material.metalness = paint.metal; } });
}
window.paintCar3D = async paint => { coat(await model, paint); redraw(); };

window.mountCar3D = async function (host, kind, id, percent, paint) {
  if (!window.CAR_FILES?.[id] || !window.DecompressionStream) return;
  if (source !== id) { source = id; model = unpack(window.CAR_FILES[id]); }
  const car = (await model).clone();
  coat(car, paint);
  if (!host.isConnected) return;
  const canvas = document.createElement('canvas');
  let renderer;
  try { renderer = new WebGLRenderer({canvas, antialias: true, alpha: true}); } catch { return; }
  renderer.toneMapping = ACESFilmicToneMapping; renderer.toneMappingExposure = 1.05;
  const scene = new Scene(); scene.environment = studioLight(renderer);
  scene.add(car, groundShadow());
  if (kind === 'battery') {
    car.traverse(m => { if (m.isMesh) { m.material = m.material.clone(); m.material.transparent = true; m.material.opacity = m.userData.role === 'paint' ? .2 : .1; m.material.depthWrite = false; } });
    scene.add(batteryPack(percent));
  }
  const shot = shots[kind] ?? shots.overview, tall = shot.tall ?? 1.08, camera = new PerspectiveCamera(22, 1, .5, 80), target = new Vector3(...shot.at);
  let yaw = shot.yaw, pitch = shot.pitch, queued = false;
  const draw = () => {
    queued = false;
    if (!canvas.isConnected) { watch.disconnect(); renderer.dispose(); renderer.forceContextLoss(); return; }
    const w = canvas.clientWidth, h = canvas.clientHeight, ratio = Math.min(devicePixelRatio, 2);
    if (!w || !h) return;
    if (canvas.width !== Math.round(w*ratio) || canvas.height !== Math.round(h*ratio)) { renderer.setPixelRatio(ratio); renderer.setSize(w, h, false); }
    camera.aspect = w/h;
    const half = Math.tan(camera.fov*Math.PI/360), far = Math.max(shot.width/2/(half*camera.aspect), tall/half) + (kind === 'overview' ? 1.1 : .7), a = yaw*Math.PI/180, b = pitch*Math.PI/180;
    camera.position.set(target.x + Math.sin(a)*Math.cos(b)*far, target.y + Math.sin(b)*far, target.z + Math.cos(a)*Math.cos(b)*far);
    camera.lookAt(target); camera.updateProjectionMatrix();
    renderer.render(scene, camera);
  };
  const ask = () => { if (!queued) { queued = true; requestAnimationFrame(draw); } };
  const watch = new ResizeObserver(ask);
  redraw = ask;
  canvas.addEventListener('pointerdown', e => { canvas.setPointerCapture(e.pointerId); });
  canvas.addEventListener('pointermove', e => {
    if (!canvas.hasPointerCapture(e.pointerId)) return;
    yaw -= e.movementX*.45; pitch = Math.max(1, Math.min(84, pitch + e.movementY*.25)); ask();
  });
  host.append(canvas); draw(); watch.observe(canvas);
  host.classList.add('ready');
};
