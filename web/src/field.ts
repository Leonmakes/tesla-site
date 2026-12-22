// Sample each page's drawing into the same dot grid as the original design.
function drawField(canvas: HTMLCanvasElement): void {
  const context = canvas.getContext('2d');
  if (!context) return;
  const ctx = context;
  const ink = document.createElement('canvas');
  ink.width = 440;
  ink.height = 134;
  const step = canvas.dataset.kind === 'overview' ? 3 : 4;
  const g = ink.getContext('2d', {willReadFrequently:true})!;
  const white = '#ede9e0', amber = '#ecb040', green = '#40d68c';
  const kind = canvas.dataset.kind;
  const setPen = (color: string, width: number) => { g.strokeStyle=color; g.fillStyle=color; g.lineWidth=width; };
  const path = (points: number[][], color = white, width = 6) => {
    setPen(color,width); g.beginPath(); points.forEach(([x,y],i) => i ? g.lineTo(x,y) : g.moveTo(x,y)); g.stroke();
  };
  const textAt = (text: string, x: number, y: number, size: number, color: string) => {
    g.font = 'bold '+size+'px Consolas, monospace'; g.fillStyle=color; g.fillText(text,x,y);
  };
  g.lineCap = 'round';
  g.lineJoin = 'round';
  if (kind === 'overview') {
    const soc = DATA.records.vehicle.soc_pct, body = new Path2D(CAR_BODY);
    g.fillStyle='#4a4945'; g.fill(body);
    g.fillStyle='#22282b'; g.fill(new Path2D(CAR_GLASS));
    setPen(white,4); g.stroke(body);
    g.fillStyle='#23402f'; g.fillRect(136,85,164,12);
    g.fillStyle=green; g.fillRect(136,85,164*soc/100,12);
    g.fillStyle=amber; g.fillRect(392,72,18,7);
    g.fillStyle='#ff5b45'; g.fillRect(22,66,14,7);
    for (const x of CAR_WHEELS) {
      setPen(white,5); g.beginPath(); g.arc(x,106,21,0,Math.PI*2); g.stroke();
      g.fillStyle='#7d7a73'; g.beginPath(); g.arc(x,106,8,0,Math.PI*2); g.fill();
    }
  } else if (kind === 'charging') {
    const samples = DATA.records.charges[0]?.samples ?? [];
    const max = Math.max(1,...samples.map(s=>s.power_kw));
    const points = samples.map((s,i)=>[20+395*i/Math.max(1,samples.length-1),113-88*s.power_kw/max]);
    if(points.length) { path(points, green,6); g.lineTo(415,120);g.lineTo(20,120);g.fillStyle='#24663e';g.fill();path(points,green,6); }
  } else if (kind === 'stats') {
    const year = DATA.defaultMonth.slice(0,4);
    const values = Array.from({length:12}, (_,i) => DATA.months[year+'-'+String(i+1).padStart(2,'0')]?.DistanceM ?? 0);
    const max = Math.max(1,...values);
    values.forEach((v,i)=>{const h=94*v/max;g.fillStyle=i===Number(DATA.defaultMonth.slice(-2))-1?amber:white;g.fillRect(10+34*i,115-h,23,Math.max(2,h));});
  } else if (kind === 'battery') {
    const values=DATA.rangeTrend.map(s=>s.average_30d_km);
    const lo=Math.min(...values),range=Math.max(1,Math.max(...values)-lo);
    const points=values.map((v,i)=>[16+398*i/Math.max(1,values.length-1),106-75*(v-lo)/range]);
    path(points,white,5); path([[14,20],[414,20]],amber,2);
  } else if (kind === 'alerts') {
    setPen(white,7);g.beginPath();g.moveTo(96,99);g.quadraticCurveTo(111,84,111,58);g.bezierCurveTo(111,7,184,7,184,58);g.quadraticCurveTo(184,85,200,99);g.closePath();g.fill();
    g.beginPath();g.arc(148,106,13,0,Math.PI);g.fill();setPen(amber,5);
    for(const r of [43,64,85]) {g.beginPath();g.arc(191,63,r,-0.64,0.64);g.stroke();}
  } else if (kind === 'login') {
    setPen(white,6);g.beginPath();g.arc(123,67,48,0,Math.PI*2);g.stroke();
    setPen(amber,6);g.beginPath();g.arc(123,62,15,Math.PI,2*Math.PI);g.stroke();g.fillRect(103,62,40,28);
    textAt('ID',208,92,72,white);
  } else if (kind === 'map') {
    // The decorative map glyph stays independent of the visibility of protected places.
    path([[20,90],[96,55],[158,72],[232,28],[310,46],[411,21]],white,5);
    path([[44,25],[101,54],[142,109],[223,88],[309,47],[400,84]],white,4);
    path([[88,116],[141,96],[205,109],[274,70],[331,85],[394,65]],green,4);
  } else if(kind === 'about') {
    textAt('>',14,88,50,amber);textAt('npm run build',58,86,40,green);
  } else {
    const trips=DATA.records.trips;
    const selected=trips.slice(-1);
    const points=selected.flatMap(t=>t.segments.flat());
    if(points.length) {
      const xs=points.map(p=>p.x),ys=points.map(p=>p.y);
      const left=Math.min(...xs),top=Math.min(...ys),sx=395/Math.max(1,Math.max(...xs)-left),sy=90/Math.max(1,Math.max(...ys)-top);
      for (const trip of selected) for(const segment of trip.segments) {
        const line=segment.map(p=>[20+(p.x-left)*sx,20+(p.y-top)*sy]);
        path(line,white,4);
        for(const [p,c] of [[line[0],amber],[line[line.length-1],green]] as const) {
          g.fillStyle=c;g.beginPath();g.arc(p[0],p[1],7,0,Math.PI*2);g.fill();
        }
      }
    }
  }

  const pixels=g.getImageData(0,0,ink.width,ink.height).data;
  const dots: {x:number;y:number;color:string}[]=[];
  for(let y=1;y<ink.height;y+=step) for(let x=1;x<ink.width;x+=step) {
    const i=(y*ink.width+x)*4;
    if(pixels[i+3]>80) dots.push({x,y,color:'rgb('+pixels[i]+','+pixels[i+1]+','+pixels[i+2]+')'});
  }
  const motion=matchMedia('(prefers-reduced-motion: reduce)');
  let pointer: {x:number;y:number}|null=null, wave: {x:number;y:number;at:number}|null=null;
  let frame=0,visible=false;
  function paint(now: number): void {
    frame=0;
    if(!canvas.isConnected) return;
    const width=canvas.clientWidth,height=canvas.clientHeight;
    const scale=Math.min(width/440,height/134);
    if(scale<=0) return;
    const dpr=Math.min(devicePixelRatio || 1,2);
    const cw=Math.round(width*dpr),ch=Math.round(height*dpr);
    if(canvas.width!==cw || canvas.height!==ch){canvas.width=cw;canvas.height=ch;}
    ctx.setTransform(dpr,0,0,dpr,0,0);
    ctx.clearRect(0,0,width,height);
    const ox=(width-440*scale)/2,oy=(height-134*scale)/2;
    const sweep=(now/18)%(width+230)-110;
    if(wave && now-wave.at>850) wave=null;
    for(const dot of dots) {
      let x=ox+dot.x*scale,y=oy+dot.y*scale;
      if(!motion.matches && pointer) {
        const dx=x-pointer.x,dy=y-pointer.y,d=Math.hypot(dx,dy)||1;
        const push=Math.max(0,1-d/58)**2*11;
        x+=dx/d*push;y+=dy/d*push;
      }
      if(!motion.matches && wave) {
        const dx=x-wave.x,dy=y-wave.y,d=Math.hypot(dx,dy)||1;
        const push=Math.max(0,1-Math.abs(d-(now-wave.at)*0.32)/16)*6;
        x+=dx/d*push;y+=dy/d*push;
      }
      ctx.fillStyle=!motion.matches && Math.abs(sweep-x)<7?'#fffaf1':dot.color;
      ctx.fillRect(x,y,Math.max(1.4,scale*step*.6),Math.max(1.4,scale*step*.6));
    }
    if(visible && !motion.matches && !document.hidden) frame=requestAnimationFrame(paint);
  }
  function redraw(): void { if(!frame) frame=requestAnimationFrame(paint); }
  const relative=(e:PointerEvent|MouseEvent)=>{const r=canvas.getBoundingClientRect();return {x:e.clientX-r.left,y:e.clientY-r.top};};
  canvas.addEventListener('pointermove',e=>{pointer=relative(e);});
  canvas.addEventListener('pointerleave',()=>{pointer=null;});
  canvas.addEventListener('click',e=>{wave={...relative(e),at:performance.now()};redraw();});
  new IntersectionObserver(entries=>{visible=entries[0].isIntersecting;redraw();}).observe(canvas);
  new ResizeObserver(redraw).observe(canvas);
  motion.addEventListener('change',redraw);document.addEventListener('visibilitychange',redraw);redraw();
}
