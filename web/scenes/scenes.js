import * as T from 'three';
// Shapes are distance fields turned into meshes, so every join stays soft. Everything here is original to this project.
const V=T.Vector3, {min,max,abs,hypot}=Math;
const rbox=(x,y,z,a,b,c,r)=>{const X=abs(x)-a+r,Y=abs(y)-b+r,Z=abs(z)-c+r;return hypot(max(X,0),max(Y,0),max(Z,0))+min(max(X,Y,Z),0)-r};
const smin=(a,b,k)=>{const h=max(k-abs(a-b),0)/k;return min(a,b)-h*h*k/4}, smax=(a,b,k)=>-smin(-a,-b,k);
function mesh(f,lo,hi,step,mat){
  const n=[0,1,2].map(i=>Math.ceil((hi[i]-lo[i])/step)+1),[nx,ny,nz]=n,v=new Float32Array(nx*ny*nz);let p=0;
  for(let k=0;k<nz;k++)for(let j=0;j<ny;j++)for(let i=0;i<nx;i++)v[p++]=f(lo[0]+i*step,lo[1]+j*step,lo[2]+k*step);
  const id=new Int32Array(nx*ny*nz).fill(-1),pos=[],idx=[],at=(i,j,k)=>i+nx*(j+ny*k);
  for(let k=0;k<nz-1;k++)for(let j=0;j<ny-1;j++)for(let i=0;i<nx-1;i++){let sx=0,sy=0,sz=0,c=0;
    for(let e=0;e<12;e++){const ax=e>>2,u=e&1,w=e>>1&1,a=[0,0,0],b=[0,0,0];a[(ax+1)%3]=b[(ax+1)%3]=u;a[(ax+2)%3]=b[(ax+2)%3]=w;b[ax]=1;
      const A=v[at(i+a[0],j+a[1],k+a[2])],B=v[at(i+b[0],j+b[1],k+b[2])];if(A<0!==B<0){const t=A/(A-B);sx+=a[0]+(b[0]-a[0])*t;sy+=a[1]+(b[1]-a[1])*t;sz+=a[2]+(b[2]-a[2])*t;c++}}
    if(c){id[at(i,j,k)]=pos.length/3;pos.push(lo[0]+(i+sx/c)*step,lo[1]+(j+sy/c)*step,lo[2]+(k+sz/c)*step)}}
  const q=(a,b,c,d,fl)=>{if(min(a,b,c,d)<0)return;fl?idx.push(a,b,c,a,c,d):idx.push(a,c,b,a,d,c)};
  for(let k=1;k<nz-1;k++)for(let j=1;j<ny-1;j++)for(let i=1;i<nx-1;i++){const A=v[at(i,j,k)]<0;
    if(A!==v[at(i+1,j,k)]<0)q(id[at(i,j-1,k-1)],id[at(i,j,k-1)],id[at(i,j,k)],id[at(i,j-1,k)],A);
    if(A!==v[at(i,j+1,k)]<0)q(id[at(i-1,j,k-1)],id[at(i-1,j,k)],id[at(i,j,k)],id[at(i,j,k-1)],A);
    if(A!==v[at(i,j,k+1)]<0)q(id[at(i-1,j-1,k)],id[at(i,j-1,k)],id[at(i,j,k)],id[at(i-1,j,k)],A)}
  const nor=new Float32Array(pos.length),h=step*.7,t=new V();
  for(let i=0;i<pos.length;i+=3){const[x,y,z]=[pos[i],pos[i+1],pos[i+2]];t.set(f(x+h,y,z)-f(x-h,y,z),f(x,y+h,z)-f(x,y-h,z),f(x,y,z+h)-f(x,y,z-h)).normalize();nor.set([t.x,t.y,t.z],i)}
  const g=new T.BufferGeometry();g.setAttribute('position',new T.Float32BufferAttribute(pos,3));g.setAttribute('normal',new T.BufferAttribute(nor,3));g.setIndex(idx);
  const m=new T.Mesh(g,mat);m.castShadow=m.receiveShadow=true;return m}
const clay=(c,o={})=>new T.MeshPhysicalMaterial({color:c,roughness:.62,sheen:.35,sheenRoughness:.6,sheenColor:new T.Color('#fff'),side:T.DoubleSide,...o});
const S=(r,m,x,y,z,sx=1,sy=1,sz=1)=>{const a=new T.Mesh(new T.SphereGeometry(r,48,32),m);a.position.set(x,y,z);a.scale.set(sx,sy,sz);a.castShadow=a.receiveShadow=true;return a};

function carY(o){ // short, soft fastback; nose +x
  const g=new T.Group(),W=[[-.98,.36],[1.0,.36]],lo=[-1.9,.12,-1.05],hi=[1.9,1.95,1.05];
  const hull=(x,y,z)=>{const t=1-.055*x*x;return rbox(x,y-.7-.03*(1-x*x*.3),z/t,1.66,.39,.84,.34)};
  const arc=(x,y)=>(hypot((x+.28)/(x>-.28?1.38:1.5),(y-.72)/.98)-1)*.82;
  const cab=(x,y,z)=>smax(smax(arc(x,y),abs(z)-.76+.24*max(y-.95,0),.3),.6-y,.1);
  const body0=(x,y,z)=>smin(hull(x,y,z),cab(x,y,z),.13);
  const body=(x,y,z)=>{let d=body0(x,y,z);for(const[wx,wy]of W)d=smax(d,-(max(hypot(x-wx,y-wy)-.43,.5-abs(z))),.07);return d};
  g.add(mesh(body,lo,hi,.028,o.body));
  const inlay=f=>(x,y,z)=>max(body0(x,y,z)-.012,f(x,y,z),-(body0(x,y,z)+.05));
  const side=(x,y,z)=>max(smax(smax(arc(x,y)+.13,1.04-y,.12),-(abs(x+.12)-.035),.04),.42-abs(z));
  const top=(x,y,z)=>smax(smax(abs(z)-.5,abs(x+.1)-1.13,.16),1.02-y,.1);
  g.add(mesh(inlay(side),lo,hi,.02,o.glass),mesh(inlay(top),lo,hi,.02,o.glass));
  g.add(mesh((x,y,z)=>max(body0(x,y,z)-.014,-(body0(x,y,z)+.05),rbox(0,y-.4,z,3,.055,2,.05)),lo,hi,.022,o.trim));
  for(const s of[-1,1]){
    g.add(mesh(inlay((x,y,z)=>rbox(x-1.5,y-.86-(1.6-x)*.12,z-s*.56,.3,.05,.24,.05)),lo,hi,.018,o.light));
    g.add(S(.1,o.body,.66,1.12,s*.87,.8,.7,1.1));
    for(const x of[-.72,.3])g.add(mesh((X,Y,Z)=>rbox(X-x,Y-.93,Z-s*.845,.1,.018,.02,.016),[x-.2,.86,s*.845-.06],[x+.2,1,s*.845+.06],.011,o.trim))}
  g.add(mesh(inlay((x,y,z)=>max(rbox(0,y-.9,z,3,.045,.66,.045),x+1.2)),lo,hi,.018,o.tail));
  for(const[wx,wy]of W)for(const s of[-1,1]){
    g.add(mesh((x,y,z)=>{const q=hypot(x-wx,y-wy)-.25,w=abs(z-s*.7)-.05;return hypot(max(q,0),max(w,0))+min(max(q,w),0)-.11},[wx-.42,-.05,s*.7-.25],[wx+.42,.78,s*.7+.25],.025,o.tyre));
    g.add(S(.22,o.trim,wx,wy,s*.83,1,1,.3));for(let i=0;i<5;i++){const a=i*Math.PI*.4;g.add(S(.045,o.hub,wx+Math.cos(a)*.12,wy+Math.sin(a)*.12,s*.888,1,1,.35))}}
  return g}
function tree(x,z,h,m,trunk){const g=new T.Group();const t=new T.Mesh(new T.CylinderGeometry(.06,.085,h*.6,20),trunk);t.position.y=h*.3;t.castShadow=true;
  g.add(t,mesh((X,Y,Z)=>smin(smin(hypot(X,Y,Z)-.42,hypot(X-.26,Y+.16,Z-.08)-.28,.2),smin(hypot(X+.25,Y+.12,Z+.1)-.3,hypot(X-.02,Y-.32,Z)-.27,.2),.2),[-.75,-.65,-.65],[.75,.75,.65],.05,m));g.children[1].position.y=h*.6+.3;g.position.set(x,0,z);return g}
function flower(x,y,z,c,m2,s=1){const g=new T.Group(),m=clay(c);for(let i=0;i<5;i++){const a=i*Math.PI*.4;g.add(S(.055,m,Math.cos(a)*.065,0,Math.sin(a)*.065,1,.55,1))}g.add(S(.04,m2,0,.02,0,1,.7,1));g.position.set(x,y,z);g.scale.setScalar(s);return g}
function cloud(x,y,z,s,m){const c=mesh((X,Y,Z)=>smax(smin(smin(hypot(X,Y,Z)-.4,hypot(X-.42,Y+.1,Z)-.28,.18),smin(hypot(X+.42,Y+.08,Z)-.3,hypot(X-.12,Y-.2,Z+.05)-.28,.18),.18),-Y-.26,.12),[-.95,-.5,-.55],[.95,.65,.55],.045,m);c.position.set(x,y,z);c.scale.setScalar(s);return c}
let seed=7;const rnd=()=>(seed=(seed*16807)%2147483647)/2147483647;

// ---- props both skins share ----
const cone=(y,h,p)=>Math.pow(max(0,1-y/h),p);
function pin(m,dot){const g=new T.Group();g.add(mesh((x,y,z)=>smin(hypot(x,y-1.35,z)-.5,max(hypot(x,z)-.4*Math.pow(max(0,min(1,y/1.2)),.8)-.015,-y,y-1.3)*.7,.12),[-.65,-.08,-.65],[.65,2,.65],.035,m));
  const d=new T.Mesh(new T.CylinderGeometry(.24,.24,.06,48),dot);d.rotation.x=Math.PI/2;d.position.set(0,1.37,.49);g.add(d);return g}
const BOLT=[[.1,.62],[-.34,-.1],[-.05,-.1],[-.12,-.62],[.34,.12],[.05,.12]];
function bolt(m,s=1,depth=.08){const h=new T.Shape(BOLT.map(p=>new T.Vector2(...p)));const g=new T.ExtrudeGeometry(h,{depth,bevelEnabled:true,bevelSize:.05,bevelThickness:.04,bevelSegments:5});const q=new T.Mesh(g,m);q.castShadow=true;q.scale.setScalar(s);return q}
function battery(shell,cap,mark){const g=new T.Group();const box=(w,h,d,r,m,x)=>{const q=mesh((X,Y,Z)=>rbox(X,Y,Z,w,h,d,r),[-w-.1,-h-.1,-d-.1],[w+.1,h+.1,d+.1],.035,m);q.position.set(x,.62,0);return q};
  g.add(box(1.25,.6,.5,.24,shell,0),box(.16,.3,.28,.1,cap,1.36),box(.12,.61,.51,.12,cap,-1.12));const b=bolt(mark,.72);b.position.set(.05,.62,.47);g.add(b);return g}
function calendar(paper,head,mark,ring){const g=new T.Group();const b=(w,h,d,r,m,x,y,z)=>{const q=mesh((X,Y,Z)=>rbox(X,Y,Z,w,h,d,r),[-w-.08,-h-.08,-d-.08],[w+.08,h+.08,d+.08],.03,m);q.position.set(x,y,z);g.add(q)};
  b(.92,.78,.14,.12,paper,0,.8,0);b(.93,.21,.16,.12,head,0,1.42,0);
  for(const x of[-.5,.5]){const r=new T.Mesh(new T.TorusGeometry(.13,.035,14,40),ring);r.position.set(x,1.64,0);r.rotation.y=Math.PI/2;r.castShadow=true;g.add(r)}
  for(let i=0;i<12;i++)g.add(S(.085,i===6?mark:head,-.57+i%4*.38,1.0-Math.floor(i/4)*.3,.14,1,1,.35));g.rotation.x=-.08;return g}
function bell(m,trim){const g=new T.Group();g.add(mesh((x,y,z)=>{const r=hypot(x,z),t=max(0,min(1,(y-.25)/1.1));const R=.36+.36*Math.pow(1-t,2.6);const d=smax(smin(r-R,hypot(x,y-1.3,z)-.36,.05),y-1.62,.1);return smax(d,.25-y,.09)*.75},[-.95,.1,-.95],[.95,1.75,.95],.035,m));
  const rim=new T.Mesh(new T.TorusGeometry(.73,.075,20,72),trim);rim.rotation.x=Math.PI/2;rim.position.y=.3;rim.castShadow=true;const top=new T.Mesh(new T.TorusGeometry(.14,.05,16,40),trim);top.position.y=1.78;top.castShadow=true;g.add(rim,top,S(.17,trim,0,.16,0));return g}
function shackle(m){const g=new T.Group();const c=new T.CatmullRomCurve3([[-.4,.9,0],[-.4,1.45,0],[-.26,1.75,0],[0,1.86,0],[.26,1.75,0],[.4,1.45,0],[.4,.9,0]].map(a=>new V(...a)));const t=new T.Mesh(new T.TubeGeometry(c,60,.1,18),m);t.castShadow=true;g.add(t);return g}
function keyhole(m){const g=new T.Group();const q=new T.Mesh(new T.CylinderGeometry(.13,.13,.06,40),m);q.rotation.x=Math.PI/2;g.add(q);const s=mesh((x,y,z)=>rbox(x,y,z,.055,.15,.03,.03),[-.1,-.2,-.06],[.1,.2,.06],.012,m);s.position.y=-.2;g.add(s);return g}
function cable(pts,m,r=.045){const t=new T.Mesh(new T.TubeGeometry(new T.CatmullRomCurve3(pts.map(a=>new V(...a))),80,r,14),m);t.castShadow=true;return t}
const at=(o,x,y,z,s=1,ry=0)=>{o.position.set(x,y,z);o.scale.setScalar(s);o.rotation.y=ry;return o};
const M={};

// ---- 小岛 ----
const islandCar=()=>carY({body:clay('#f28f8a',{roughness:.4,clearcoat:.5}),glass:clay('#5f7f8a',{roughness:.1,clearcoat:1}),trim:clay('#fff6e8'),hub:clay('#c9b7a8'),tyre:clay('#5b4a52'),light:clay('#fff0b8',{emissive:'#ffd980',emissiveIntensity:.5}),tail:clay('#c94a4a')});
const LEAF=['#7fb77e','#94c587','#f3b6bd','#f7cdd0'],SKY={pow:1.14,sky:'#f3fbff',gnd:'#c4e4e6',key:'#fff1d6'};
function house(){const h=new T.Group();h.add(mesh((x,y,z)=>rbox(x,y-.45,z,.55,.5,.45,.07),[-.7,-.1,-.6],[.7,1.05,.6],.035,clay('#fff6e8')),mesh((x,y,z)=>smax(smax((abs(z)*.8+(y-1.42)*.62),.86-y,.06),abs(x)-.68,.08),[-.85,.7,-.9],[.85,1.6,.9],.035,clay('#e88c6d')),mesh((x,y,z)=>smax(max(abs(x-.18)-.13,y>.42?hypot(x-.18,y-.42)-.13:-1),abs(z-.46)-.03,.02),[0,.02,.38],[.4,.62,.54],.02,clay('#8bb0b8')),S(.11,clay('#8bb0b8'),-.25,.56,.44,1,1,.3));return h}
function islet(rx=3.1,rz=1.35){const g=new T.Group(),R=(x,z)=>{const a=Math.atan2(z,x);return hypot(x/rx,z/rz)*(1-.03*Math.sin(a*3)-.025*Math.cos(a*5))};
  g.add(mesh((x,y,z)=>smax((R(x,z)-1)*rz,abs(y+.17)-.17,.2),[-rx-.35,-.45,-rz-.35],[rx+.35,.12,rz+.35],.05,clay('#a9cf8c')),
    mesh((x,y,z)=>smax((R(x,z)-.93*Math.sqrt(max(.0004,1+(y+.25)/.85)))*rz*.6,smax(y+.24,-1.02-y,.1),.12)*.8,[-rx,-1.2,-rz],[rx,-.15,rz],.05,clay('#dcae88',{emissive:'#c98f63',emissiveIntensity:.28})));return g}
function plant(sc,trees,flowers,keep=()=>true){const trunk=clay('#a9785a');trees.forEach(([x,z,h,k,s=1])=>{const t=tree(x,z,h,clay(LEAF[k]),trunk);t.scale.setScalar(s);sc.add(t)});
  for(let i=0;i<flowers;i++){const a=rnd()*6.28,r=.25+rnd()*.62,x=Math.cos(a)*r*3.1,z=Math.sin(a)*r*1.35;if(keep(x,z))sc.add(flower(x,.03,z,['#fff','#ffd36e','#f6a7b4'][i%3],clay('#f2b84b'),.95))}}
const small=(name,build,o={})=>{M['island-'+name]=()=>{const sc=new T.Scene();sc.add(islet());build(sc);return{sc,pos:[0,3.1,11.5],at:[0,.72,0],fov:18.6,size:[802,480],...SKY,...o}}};
const path=(sc,f,w=.34,m=clay('#f4e6cf'))=>sc.add(mesh((x,y,z)=>smax((abs(z-f(x))-w)*.8,smax(abs(y)-.03,hypot(x/2.95,z/1.24)*1.2-1.2,.03),.03),[-3.1,-.08,-1.4],[3.1,.08,1.4],.035,m));
const white=()=>clay('#fff6e8'),blue=()=>clay('#7fb6c4',{roughness:.4}),coral=()=>clay('#ee827c',{roughness:.4,clearcoat:.4}),gold=()=>clay('#f5c25b',{roughness:.35,clearcoat:.5});
small('trips',sc=>{const f=x=>.3*Math.sin(x*1.25);path(sc,f);sc.add(at(islandCar(),.35,.03,f(.35)+.02,.56,-.22));
  const flag=(x,z,m)=>{const g=new T.Group(),p=new T.Mesh(new T.CylinderGeometry(.03,.035,1.25,16),white());p.position.y=.62;p.castShadow=true;g.add(p,mesh((X,Y,Z)=>rbox(X-.28,Y-1.03,Z-.05*Math.sin(X*8),.27,.18,.03,.03),[-.05,.8,-.12],[.62,1.26,.12],.022,m));g.position.set(x,0,z);return g};
  sc.add(flag(-2.45,.35,blue()),flag(2.25,-.5,coral()));plant(sc,[[-1.75,-.75,1.1,0],[-.95,-.95,1.3,2],[1.45,-.95,1.05,1]],24,(x,z)=>abs(z-f(x))>.5)});
small('map',sc=>{path(sc,x=>.28*Math.cos(x*1.1));const p=pin(coral(),white());sc.add(at(p,.25,.03,.3,.86));plant(sc,[[-2.3,-.25,1.15,0],[-1.4,-.8,1.35,1],[2.35,-.2,1.1,2],[1.5,-.85,1.2,0]],26,(x,z)=>abs(z-.28*Math.cos(x*1.1))>.48);sc.add(at(house(),-1.35,.02,.62,.6,.35))});
const post=(shell,face,mark)=>{const g=new T.Group();const b=(w,h,d,r,m,x,y,z)=>{const q=mesh((X,Y,Z)=>rbox(X,Y,Z,w,h,d,r),[-w-.08,-h-.08,-d-.08],[w+.08,h+.08,d+.08],.028,m);q.position.set(x,y,z);g.add(q)};
  b(.42,.09,.32,.08,face,0,.07,0);b(.32,.86,.22,.17,shell,0,.92,0);b(.21,.3,.05,.05,face,0,1.26,.2);const k=bolt(mark,.3,.05);k.position.set(0,1.26,.26);g.add(k);return g};
small('charging',sc=>{const c=islandCar();sc.add(at(c,.62,.03,.12,.72,Math.PI+.3));sc.add(at(post(white(),coral(),gold()),-1.75,.02,.05,1,.25));
  sc.add(cable([[-1.45,.62,.2],[-1.2,.22,.62],[-.85,.1,.8],[-.55,.28,.86],[-.42,.62,.62]],clay('#5b4a52')));plant(sc,[[-2.6,-.15,1.05,1],[2.45,-.45,1.25,0],[1.7,-.95,1.1,2]],24,(x,z)=>x<-2||x>2||z>.95)});
small('battery',sc=>{sc.add(at(battery(clay('#8cc79a',{roughness:.35,clearcoat:.5}),white(),gold()),.1,.02,.2,1.1,-.2));plant(sc,[[-2.3,-.3,1.2,2],[2.4,-.3,1.1,0],[-1.6,-.9,1.0,1]],26,(x,z)=>abs(x)>1.7||z>.95)});
small('stats',sc=>{sc.add(at(calendar(white(),coral(),gold(),blue()),.1,.02,.2,1,-.18));plant(sc,[[-2.35,-.1,.85,0],[-1.6,-.5,1.15,1],[1.55,-.6,1.4,2],[2.35,-.1,1.05,0]],26,(x,z)=>abs(x)>1.2||z>.75)});
small('alerts',sc=>{sc.add(at(bell(gold(),white()),.05,.06,.2,.98,.2));plant(sc,[[-2.3,-.2,1.2,0],[-1.45,-.75,1.05,3],[1.6,-.7,1.3,1],[2.4,-.1,.95,2]],28,(x,z)=>abs(x)>1||z>.95)});
small('about',sc=>{path(sc,x=>.62+.1*Math.sin(x*1.4),.27);sc.add(at(house(),-.35,.02,-.2,1.02,.25),at(islandCar(),1.35,.03,.62,.46,-.12));plant(sc,[[-2.25,-.2,1.3,2],[-1.5,-.8,1.2,0],[1.15,-.8,1.4,1],[2.35,-.3,1.1,3]],26,(x,z)=>z<.25&&abs(x+.35)>.85||z>.98)});
small('login',sc=>{const g=new T.Group();g.add(shackle(clay('#fff6e8',{roughness:.3,clearcoat:.6})),mesh((x,y,z)=>rbox(x,y-.58,z,.72,.56,.32,.22),[-.85,-.05,-.45],[.85,1.25,.45],.032,coral()),at(keyhole(clay('#7a3c42')),0,.66,.33,1.05));sc.add(at(g,.05,.02,.2,1,-.2));
  plant(sc,[[-2.3,-.2,1.2,1],[-1.45,-.75,1.0,2],[1.6,-.7,1.25,0],[2.4,-.1,1.0,3]],28,(x,z)=>abs(x)>1||z>.8)});
M['island-overview']=()=>{const sc=new T.Scene(),grass=clay('#a9cf8c'),soil=clay('#dcae88',{emissive:'#c98f63',emissiveIntensity:.28});
  sc.add(mesh((x,y,z)=>{const r=hypot(x,z),a=Math.atan2(z,x),R=3.3+.14*Math.sin(a*3)+.1*Math.cos(a*5);return smax(r-R,abs(y+.2)-.2,.22)},[-3.8,-.5,-3.8],[3.8,.15,3.8],.06,grass),
    mesh((x,y,z)=>{const r=hypot(x,z),a=Math.atan2(z,x),k=(y+.3)/1.7;return smax(r-(3.05+.12*Math.sin(a*4))*Math.sqrt(max(.02,1+k)),y+.3,.15)*.6},[-3.5,-2.1,-3.5],[3.5,-.2,3.5],.08,soil));
  const road=clay('#f4e6cf'),ring=mesh((x,y,z)=>smax(abs(hypot(x,z*1.12)-2.05)-.52,abs(y)-.035,.03),[-2.8,-.1,-2.8],[2.8,.1,2.8],.035,road);sc.add(ring);
  const c=islandCar();c.scale.setScalar(.52);c.position.set(.35,.03,1.83);c.rotation.y=.05;sc.add(c);
  const leaf=[clay('#7fb77e'),clay('#94c587'),clay('#f3b6bd'),clay('#f7cdd0')],trunk=clay('#a9785a');
  [[-2.75,.9,1.2,0],[-2.5,-1.5,1.5,2],[2.75,-.9,1.4,1],[1.9,-2.35,1.2,3],[2.85,.55,1.0,2],[-.2,-2.85,1.3,0],[-1.2,-2.65,1.0,1]].forEach(([x,z,h,k])=>sc.add(tree(x,z,h,leaf[k],trunk)));
  const h=house();h.position.set(-.25,0,-.35);h.rotation.y=.35;sc.add(h);
  const pond=new T.Mesh(new T.CylinderGeometry(.42,.42,.04,48),new T.MeshPhysicalMaterial({color:'#8fd0dc',roughness:.08,clearcoat:1}));pond.scale.z=.7;pond.position.set(.85,.015,.35);pond.receiveShadow=true;sc.add(pond);
  for(let i=0;i<34;i++){const a=rnd()*6.28,r=i%2?2.85+rnd()*.25:rnd()*1.25,x=Math.cos(a)*r,z=Math.sin(a)*r;if(hypot(x+.25,z+.35)<.85||hypot(x-.85,z-.35)<.55)continue;sc.add(flower(x,.04,z,['#fff','#ffd36e','#f6a7b4'][i%3],clay('#f2b84b'),.8))}
  const w=clay('#fff',{roughness:.9,emissive:'#fff',emissiveIntensity:.18});sc.add(cloud(-3.6,1.9,-1.6,1.1,w),cloud(3.7,2.6,-1.2,.85,w),cloud(3.4,-1.1,1.4,.8,w),cloud(-3.7,-1.2,.9,.7,w));
  return{sc,pos:[0,4.6,12.6],at:[0,.42,0],fov:28.5,size:[1358,1050],pow:1.14,sky:'#f3fbff',gnd:'#c4e4e6',key:'#fff1d6'}};

// ---- 草莓蛋糕 ----
const sweet=()=>{const cream=clay('#fff6ea',{roughness:.5}),sponge=clay('#f3cf98',{roughness:.9}),jam=clay('#ee6f7f',{roughness:.22,clearcoat:.8}),red=clay('#ea4a55',{roughness:.3,clearcoat:.6}),seed2=clay('#ffdf8e'),leaf=clay('#79b46c'),plate=clay('#ffffff',{roughness:.25,clearcoat:.7});plate.side=T.DoubleSide;return{cream,sponge,jam,red,seed2,leaf,plate}};
const cakeCar=()=>carY({body:clay('#fff3ee',{roughness:.3,clearcoat:.7}),glass:clay('#7f6470',{roughness:.1,clearcoat:1}),trim:clay('#f28a9b'),hub:clay('#fff'),tyre:clay('#6a4a50'),light:clay('#ffe9ae',{emissive:'#ffd980',emissiveIntensity:.5}),tail:clay('#e8485a')});
const swirlOf=cream=>{return s=>{const q=mesh((x,y,z)=>{const r=hypot(x,z),a=Math.atan2(z,x),t=max(0,min(1,y/.62));return smax(r-.34*Math.pow(1-t,.75)*(1+.13*Math.cos(7*a+t*7))-.01,-y,.05)*.6},[-.45,-.05,-.45],[.45,.7,.45],.022,cream);q.scale.setScalar(s);return q};};
const berries=()=>{const {red,seed2,leaf}=sweet();
  const berryG=(()=>{const g=new T.Group();const f=(x,y,z)=>{const r=hypot(x,z),t=(y+.02)/.36;return (hypot(r/(1+.28*max(-1,min(1,t))),y*.86)-.27)*.85};g.add(mesh(f,[-.42,-.42,-.42],[.42,.42,.42],.025,red));
    for(let i=0;i<46;i++){const y=1-2*(i+.5)/46,q=Math.sqrt(1-y*y),a=i*2.4,d=new V(Math.cos(a)*q,y,Math.sin(a)*q);if(y>.72)continue;let t=.1;for(let k=0;k<24;k++)t-=f(d.x*t,d.y*t,d.z*t)*.8;const s=S(.02,seed2,d.x*t,d.y*t,d.z*t,.8,1.3,.8);s.castShadow=false;g.add(s)}
    for(let i=0;i<6;i++){const a=i*Math.PI/3;const l=S(.11,leaf,Math.cos(a)*.13,.3,Math.sin(a)*.13,1.25,.22,.55);l.rotation.set(0,-a,-.28,'YXZ');g.add(l)}const st=S(.035,leaf,0,.36,0,1,2.2,1);g.add(st);return g})();
  return (x,y,z,s,rx,rz)=>{const b=berryG.clone();b.position.set(x,y,z);b.scale.setScalar(s);b.rotation.set(rx,rnd()*6,rz);return b};};
const macaron=cream=>(x,y,z,s,k,rz=0)=>{const g=new T.Group(),m=clay(k,{roughness:.55});for(const u of[-1,1]){g.add(S(.34,m,0,u*.13,0,1,.5,1));const f=new T.Mesh(new T.TorusGeometry(.31,.045,12,48),m);f.rotation.x=Math.PI/2;f.position.y=u*.085;f.castShadow=true;g.add(f)}g.add(S(.31,cream,0,0,0,1,.28,1));g.position.set(x,y,z);g.scale.setScalar(s);g.rotation.z=rz;return g};
const COLS=['#f7a9b5','#bfe0cf','#ffe09a','#fff'],WARM={pow:1.17,sky:'#fffafa',gnd:'#fbdde0',key:'#fff3e4'};
// A long slice: sponge, jam and cream under strawberry icing, on a plate.
function slice(sc,m){const L=2.55,D=.98,box=(w,h,d,y,mat,r)=>{const q=mesh((X,Y,Z)=>rbox(X,Y,Z,w,h,d,r),[-w-.1,-h-.1,-d-.1],[w+.1,h+.1,d+.1],.04,mat);q.position.y=y;sc.add(q)};
  box(L,.13,D,-.2,m.cream,.1);box(L-.02,.15,D-.02,-.42,m.sponge,.08);box(L+.01,.06,D+.01,-.58,m.jam,.05);box(L-.02,.14,D-.02,-.73,m.sponge,.08);
  const icing=clay('#f7a3b0',{roughness:.28,clearcoat:.7}),drip=(x,z)=>.25+.1*Math.sin(x*3.1+z)+.07*Math.sin(x*5.3+1);
  sc.add(mesh((x,y,z)=>smax(rbox(x,y+.35,z,L+.05,.36,D+.05,.13),(-(y+drip(x,z)))*.8,.08),[-L-.15,-.6,-D-.15],[L+.15,.1,D+.15],.04,icing));
  const pts=[[0,-.05],[2.1,-.05],[2.95,0],[3.2,.08],[3.24,.13],[3.18,.14],[2.9,.06],[2.2,.02],[0,.02]].map(a=>new T.Vector2(...a)),p=new T.Mesh(new T.LatheGeometry(new T.SplineCurve(pts).getPoints(80),160),m.plate);p.scale.z=.5;p.position.y=-.92;p.receiveShadow=true;sc.add(p)}
function sprinkle(sc,n,keep){for(let i=0;i<n;i++){const x=(rnd()-.5)*4.7,z=(rnd()-.5)*1.6,q=new T.Mesh(new T.CapsuleGeometry(.022,.09,6,12),clay(COLS[i%4]));if(!keep(x,z))continue;q.position.set(x,.03,z);q.rotation.set(Math.PI/2,0,rnd()*6);q.castShadow=true;sc.add(q)}}
const treat=(name,build,o={})=>{M['cake-'+name]=()=>{const sc=new T.Scene(),m=sweet();slice(sc,m);const swirl=swirlOf(m.cream),berry=berries(),top=(x,z,s=.8,b=true)=>{const q=swirl(s);q.position.set(x,-.01,z);sc.add(q);if(b)sc.add(berry(x,.76*s-.02,z,.9*s,.12,.08))};
  build(sc,{...m,swirl,berry,top,mac:macaron(m.cream)});return{sc,pos:[0,3.1,11.5],at:[0,.5,0],fov:19.2,size:[802,480],...WARM,...o}}};
treat('trips',(sc,k)=>{sc.add(at(cakeCar(),.15,.01,-.02,.66,-.25));for(let i=0;i<6;i++)sc.add(S(.075,k.cream,-2.1+i*.21,.02,.35+.18*Math.sin(i*1.1),1.3,.35,1));k.top(-2.05,-.5,.85);k.top(2.05,-.42,.85);k.top(1.55,.62,.5,false);sprinkle(sc,44,(x,z)=>abs(x)>1.3||z>.65)});
treat('map',(sc,k)=>{const biscuit=clay('#e2b27a',{roughness:.85});const p=pin(clay('#e8505f',{roughness:.3,clearcoat:.7}),k.cream);sc.add(at(p,0,.05,.1,.88));const d=mesh((x,y,z)=>smax(hypot(x,z)-.62-.03*Math.cos(Math.atan2(z,x)*14),abs(y)-.05,.05),[-.8,-.12,-.8],[.8,.12,.8],.03,biscuit);d.position.set(0,.05,.1);sc.add(d);
  k.top(-1.95,-.35,.9);k.top(-1.2,.5,.55,false);k.top(1.95,-.35,.9);k.top(1.2,.5,.55,false);sprinkle(sc,44,(x,z)=>abs(x)>.8)});
treat('charging',(sc,k)=>{sc.add(at(cakeCar(),.7,.01,.02,.72,Math.PI+.3));
  const glass=new T.MeshPhysicalMaterial({color:'#fff',roughness:.08,clearcoat:1,transparent:true,opacity:.32,side:T.DoubleSide}),cup=new T.Mesh(new T.CylinderGeometry(.46,.34,1.15,64,1,true),glass),milk=new T.Mesh(new T.CylinderGeometry(.42,.32,.98,64),clay('#f9a9b8',{roughness:.35,clearcoat:.5}));cup.position.set(-1.75,.6,0);milk.position.set(-1.75,.52,0);milk.castShadow=true;sc.add(milk,cup);
  const foam=k.swirl(1.15);foam.position.set(-1.75,.97,0);sc.add(foam,k.berry(-1.6,1.42,.14,.55,.1,-.2));const b=bolt(clay('#fff6ea'),.42,.05);b.position.set(-1.75,.55,.38);b.rotation.x=.1;sc.add(b);
  sc.add(cable([[-1.36,.5,.12],[-1.05,.14,.6],[-.75,.09,.78],[-.5,.26,.82],[-.34,.62,.55]],clay('#e8505f',{roughness:.35})));sprinkle(sc,40,(x,z)=>x>2.1||x<-2.25||z>.72)});
treat('battery',(sc,k)=>{sc.add(at(battery(clay('#f9a9b8',{roughness:.3,clearcoat:.6}),k.cream,clay('#fff6ea')),0,0,.1,.98,-.2));sc.add(k.berry(-.15,1.42,.05,.72,.1,.1));const f=k.swirl(.7);f.scale.y=.4;f.position.set(-.15,1.18,.05);sc.add(f);k.top(-2.0,-.35,.8);k.top(2.05,-.35,.8);sprinkle(sc,44,(x,z)=>abs(x)>1.6||z>.75)});
treat('stats',(sc,k)=>{sc.add(at(calendar(k.cream,clay('#f58fa2',{roughness:.4}),clay('#e8404f'),clay('#e2b27a')),0,0,.1,1,-.18));k.top(-1.95,-.3,.85);k.top(1.95,-.3,.85);sc.add(k.mac(-1.25,.22,.5,.62,'#bfe0cf'),k.mac(1.3,.22,.5,.62,'#ffe09a'));sprinkle(sc,40,(x,z)=>abs(x)>1.05||z>.7)});
treat('alerts',(sc,k)=>{sc.add(at(bell(clay('#ef6f80',{roughness:.28,clearcoat:.7}),k.cream),0,.05,.1,.96,.2));k.top(-1.9,-.3,.85);k.top(1.9,-.3,.85);k.top(-1.15,.55,.5,false);k.top(1.2,.55,.5,false);sprinkle(sc,40,(x,z)=>abs(x)>1||z>.8)});
treat('about',(sc,k)=>{const tin=mesh((x,y,z)=>{const r=hypot(x,z),a=Math.atan2(z,x),t=y/.7;return smax((r-(.5+.16*t)-.025*Math.cos(a*22))*.8,abs(y-.35)-.35,.04)},[-.8,-.05,-.8],[.8,.78,.8],.022,clay('#ef6f80')),top=k.swirl(1.9);top.position.set(0,.66,.1);tin.position.set(0,.02,.1);sc.add(tin,top,k.berry(0,1.86,.1,.72,.1,.1));
  sc.add(k.mac(-1.35,.22,.3,.8,'#bfe0cf'),k.mac(-1.3,.63,.3,.76,'#f7a9b5'),k.mac(1.38,.22,.35,.8,'#ffe09a'));k.top(-2.1,-.4,.75);k.top(2.1,-.4,.75);sprinkle(sc,40,(x,z)=>abs(x)>.8)});
treat('login',(sc,k)=>{const b=k.berry(0,.7,.1,2.05,.05,0);b.rotation.y=.4;sc.add(at(shackle(k.cream),0,.12,.02,1),b,at(keyhole(clay('#6b2030')),0,.62,.74,1.1));k.top(-1.9,-.3,.85);k.top(1.9,-.3,.85);sprinkle(sc,44,(x,z)=>abs(x)>.9||z>.85)});
M['cake-overview']=()=>{const sc=new T.Scene();
  const {cream,sponge,jam,plate}=sweet(),R=2.5,swirl=swirlOf(cream),berry=berries();plate.side=T.DoubleSide;
  const disc=(r,h,y,m,k=.12)=>{const q=mesh((X,Y,Z)=>{const a=hypot(X,Z)-r+k,b=abs(Y)-h/2+k;return hypot(max(a,0),max(b,0))+min(max(a,b),0)-k},[-r-.12,-h/2-.12,-r-.12],[r+.12,h/2+.12,r+.12],.05,m);q.position.y=y;return q};
  sc.add(disc(R-.05,.42,-.38,cream,.14),disc(R-.02,.3,-.7,sponge,.1),disc(R+.0,.14,-.9,jam,.06),disc(R-.02,.3,-1.1,sponge,.1),disc(R,.18,-1.33,cream,.08));
  const drip=a=>.17+.14*Math.sin(a*7)+.1*Math.sin(a*11+1)+.06*Math.sin(a*3);
  sc.add(mesh((x,y,z)=>{const r=hypot(x,z),a=Math.atan2(z,x);return smax(smax(r-R-.05,y+.1,.12),max(-(y+.3+drip(a)),r-R+.0>-.25?-9:-(y+.3)),.09)*.75},[-2.75,-.9,-2.75],[2.75,.05,2.75],.045,clay('#f7a3b0',{roughness:.28,clearcoat:.7})));
  {const pts=[[0,-.06],[2.2,-.06],[2.9,-.02],[3.18,.06],[3.25,.1],[3.26,.14],[3.22,.16],[3.1,.13],[2.75,.05],[2.3,.02],[0,.02]].map(a=>new T.Vector2(...a));const q=new T.Mesh(new T.LatheGeometry(new T.SplineCurve(pts).getPoints(90),160),plate);plate.side=T.DoubleSide;q.position.y=-1.44;q.receiveShadow=true;sc.add(q)}
  const n=13,one=swirl(1);for(let i=0;i<n;i++){const a=i/n*Math.PI*2+.24,x=Math.cos(a)*2.12,z=Math.sin(a)*2.12,q=one.clone();q.position.set(x,-.13,z);const front=z>.9;q.scale.setScalar(front?.72:1);sc.add(q);if(i%2===0&&!front)sc.add(berry(x,.62,z,.92,.15,.1))}
  const c=cakeCar();c.scale.setScalar(.82);c.rotation.y=-.42;c.position.set(0,-.12,.12);sc.add(c);
  c.add(berry(-.35,1.98,0,1.15,.12,-.12));const bed=swirl(.95);bed.scale.y=.42;bed.position.set(-.35,1.66,0);c.add(bed);
  const mac=macaron(cream);
  sc.add(mac(-2.42,-1.06,1.72,.74,'#bfe0cf'),mac(-1.9,-1.08,2.12,.74,'#f7a9b5'),berry(2.1,-1.17,2.05,.92,.3,1.25),berry(2.62,-1.2,1.5,.78,-.2,-1.1));
  const cols=['#f7a9b5','#bfe0cf','#ffe09a','#fff'];for(let i=0;i<46;i++){const a=rnd()*6.28,r=Math.sqrt(rnd())*1.75,q=new T.Mesh(new T.CapsuleGeometry(.022,.09,6,12),clay(cols[i%4]));q.position.set(Math.cos(a)*r,-.08,Math.sin(a)*r);q.rotation.set(Math.PI/2,0,rnd()*6);q.castShadow=true;sc.add(q)}
  return{sc,pos:[0,3.7,12.9],at:[0,.02,0],fov:24,size:[1386,1200],pow:1.17,sky:'#fffafa',gnd:'#fbdde0',key:'#fff3e4'}};

// Average many hard-shadowed frames, with the light moved each time, into one soft picture on a clear background.
window.render=(name,N=130,k=1)=>{seed=7;const s=M[name](),w=Math.round(s.size[0]*k),h=Math.round(s.size[1]*k),r=new T.WebGLRenderer({antialias:true,alpha:true,preserveDrawingBuffer:true});r.setClearColor(0,0);r.setSize(w,h);r.shadowMap.enabled=true;r.shadowMap.type=T.PCFSoftShadowMap;r.toneMapping=T.NoToneMapping;
  const cam=new T.PerspectiveCamera(s.fov,w/h,.5,100);cam.position.set(...s.pos);cam.lookAt(...s.at);
  const room=new T.Scene(),bm=(c,i)=>new T.MeshBasicMaterial({color:new T.Color(c).multiplyScalar(i),side:T.DoubleSide});room.add(new T.Mesh(new T.SphereGeometry(20,32,16),bm(s.sky,.55)));const p=new T.Mesh(new T.PlaneGeometry(9,5),bm('#fff',5));p.position.set(3,9,4);p.lookAt(0,0,0);room.add(p);const p2=new T.Mesh(new T.PlaneGeometry(3,9),bm('#fff',3));p2.position.set(-10,4,4);p2.lookAt(0,0,0);room.add(p2);
  const pm=new T.PMREMGenerator(r);s.sc.environment=pm.fromScene(room,.03).texture;s.sc.environmentIntensity=(s.env??1)*.42;
  const L=new T.DirectionalLight('#fff',1);L.castShadow=true;L.shadow.mapSize.set(2048,2048);Object.assign(L.shadow.camera,{left:-7,right:7,top:7,bottom:-7,near:1,far:40});L.shadow.bias=-.0006;L.shadow.normalBias=.03;L.shadow.radius=3;s.sc.add(L,L.target);L.target.position.set(0,.5,0);
  const acc=new Float32Array(w*h*4),gl=r.getContext(),px=new Uint8Array(w*h*4),key=new V(...(s.side??[4.5,7,5])).normalize(),sky=new T.Color(s.sky),gnd=new T.Color(s.gnd),kc=new T.Color(s.key),d=new V();let wt=0;
  for(let i=0;i<N;i++){const sun=i%3===0;const u=(i+.5)/N,ph=i*2.399963;if(sun){d.set(rnd()-.5,rnd()-.5,rnd()-.5).multiplyScalar(.28).add(key).normalize();L.color.copy(kc);L.intensity=(s.pow??1)*4.7}else{const y=Math.sqrt(1-u*.97),q=Math.sqrt(1-y*y);d.set(Math.cos(ph)*q,y,Math.sin(ph)*q);L.color.copy(sky).lerp(gnd,.35*(1-y));L.intensity=(s.pow??1)*3.9}
    L.position.copy(d).multiplyScalar(18);cam.setViewOffset(w,h,rnd()-.5,rnd()-.5,w,h);r.render(s.sc,cam);gl.readPixels(0,0,w,h,gl.RGBA,gl.UNSIGNED_BYTE,px);for(let q=0;q<px.length;q++)acc[q]+=px[q];wt++}
  const out=document.createElement('canvas');out.width=w;out.height=h;const g=out.getContext('2d'),im=g.createImageData(w,h);for(let y=0;y<h;y++)for(let x=0;x<w;x++){const a=((h-1-y)*w+x)*4,b=(y*w+x)*4,A=acc[a+3]/wt;for(let q=0;q<3;q++)im.data[b+q]=A?min(255,acc[a+q]/wt*255/A):0;im.data[b+3]=A}g.putImageData(im,0,0);r.dispose();r.forceContextLoss();return out.toDataURL('image/png')};

window.sceneNames=Object.keys(M);
