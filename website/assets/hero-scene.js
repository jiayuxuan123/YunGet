(()=>{'use strict';
const steps=['解析：客户端在本机识别分享并向网盘取得文件直链。','传输：TurboDL 直接向源端请求文件；源站支持时分段接收，无云取文件中转。','保存：客户端按位置写入目标文件，并核验完整性。'];
function mount(el){
 if(el.dataset.hsMounted)return;
 const stage=el.querySelector('[data-hs-stage]'),cv=el.querySelector('[data-hs-canvas]'),fb=el.querySelector('[data-hs-fallback]'),controls=el.querySelector('[data-hs-controls]'),status=el.querySelector('[data-hs-status]'),buttons=[...el.querySelectorAll('[data-hs-step]')],play=el.querySelector('[data-hs-play]'),scrub=el.querySelector('[data-hs-scrub]'),timeline=el.querySelector('[data-hs-timeline]'),timeLabel=el.querySelector('[data-hs-time]');
 if(!stage||!cv||!fb||!controls||!status||buttons.length!==3)return;
 let ctx;try{ctx=cv.getContext('2d')}catch(_){return}if(!ctx)return;
 el.dataset.hsMounted='yes';
 const reduce=matchMedia('(prefers-reduced-motion: reduce)'),fine=matchMedia('(hover:hover) and (pointer:fine)'),forced=matchMedia('(forced-colors: active)'),hasIO=typeof IntersectionObserver==='function';
 const grid=(x,y)=>Array.from({length:8},(_,i)=>[x+(1.5-Math.floor(i/2))*.44,y,(i%2?.32:-.32)]);
const layout=[grid(-4.15,1.58),Array.from({length:8},(_,i)=>[2.37-Math.floor(i/2)*1.58,1.42,i%2?.20:-.20]),grid(4.15,.47)];
const copy=a=>a.map(v=>v.slice()),mix=(a,b,t)=>a+(b-a)*t;
const PARSE=520,TRANSFER=1480,CYCLE=2800;
let paintEvery=31,gradientLimit=18,paintEMA=0,paintSamples=0,calm=0;
let step=0,pos=copy(layout[0]),from=copy(pos),moving=false,manualTarget=null,manualAt=0,autoplay=!!play&&!reduce.matches&&!forced.matches&&hasIO,clock=150,alpha=1,energy=1,raf=0,lastTick=0,lastPaint=0,visible=!hasIO,broken=false,suspended=false;
 const dialogs=[...document.querySelectorAll("dialog")];let modalOpen=dialogs.some(d=>d.open);
 let W=0,H=0,S=1,mx=0,my=0,A=.36,B=.55,da=0,db=0,ta=0,tb=0,colors;
 const rot=(v,a,b)=>{const x=v[0]*Math.cos(a)-v[2]*Math.sin(a),z=v[0]*Math.sin(a)+v[2]*Math.cos(a);return [x,v[1]*Math.cos(b)-z*Math.sin(b),v[1]*Math.sin(b)+z*Math.cos(b)]};
 const raw=(v,a,b)=>{const p=rot(v,a,b),q=28/Math.max(1,28-p[2]);return [p[0]*q,-p[1]*q,p[2]]};
let camCosA=1,camSinA=0,camCosB=1,camSinB=0,yawMax=.26,pitchMax=.15;
const light=[-.43,.84,.33];
let lightView=light;
function camera(v){const x=v[0]*camCosA-v[2]*camSinA,z=v[0]*camSinA+v[2]*camCosA;return[x,v[1]*camCosB-z*camSinB,v[1]*camSinB+z*camCosB]}
function updateCamera(){camCosA=Math.cos(A+da);camSinA=Math.sin(A+da);camCosB=Math.cos(B+db);camSinB=Math.sin(B+db);lightView=camera(light)}
function projectCam(u){const q=28/Math.max(1,28-u[2]);return[W/2+(u[0]*q-mx)*S,H*.47+(-u[1]*q-my)*S,u[2]]}
const project=v=>projectCam(camera(v));
const dot=(a,b)=>a[0]*b[0]+a[1]*b[1]+a[2]*b[2];
const unit=v=>{const k=Math.hypot(...v)||1;return v.map(n=>n/k)};
 const cap=(n,a,b)=>Math.min(b,Math.max(a,n));
 const rgb=(c,k=1)=>'rgb('+c.map(v=>Math.round(cap(v*k,0,255))).join(',')+')';
function palette(){
 const css=getComputedStyle(el),accent=css.getPropertyValue('--hs-accent').trim()||css.getPropertyValue('--yu-accent').trim()||css.getPropertyValue('--brand').trim(),dark=document.documentElement.dataset.yunAppearance==='dark';
 ctx.fillStyle=dark?'#83abe5':'#285aa9';if(accent)ctx.fillStyle=accent;
 const m=/^#([a-f0-9]{6})$/i.exec(ctx.fillStyle),rm=/^rgb\(\s*(\d+(?:\.\d+)?)\D+(\d+(?:\.\d+)?)\D+(\d+(?:\.\d+)?)/.exec(ctx.fillStyle),sm=/^color\(srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)/.exec(ctx.fillStyle);
 const a=m?[0,2,4].map(i=>parseInt(m[1].slice(i,i+2),16)):rm?rm.slice(1).map(Number):sm?sm.slice(1).map(n=>Number(n)*255):dark?[131,171,229]:[40,90,169];
 const c=dark?{floor:[37,42,51],rail:[82,98,116],base:[91,108,129],metal:[165,180,200],case:[113,131,155],graphite:[61,76,95],file:[225,235,248],ink:[207,219,236]}:{floor:[231,234,237],rail:[110,126,143],base:[159,172,188],metal:[211,220,231],case:[175,190,206],graphite:[89,108,132],file:[245,248,251],ink:[61,72,87]};
 return Object.assign(c,{accent:a,dark});
}
function aColor(c,a){return 'rgba('+c.map(Math.round).join(',')+','+a+')'}
function fit(){
 const ratio=W/H,blend=cap((ratio-.8)/.85,0,1),wide=cap((ratio-1.65)/.90,0,1);
 A=mix(mix(1.06,.34,blend),.13,wide);B=mix(mix(.90,.56,blend),.29,wide);yawMax=mix(.26,.115,wide);pitchMax=mix(.15,.08,wide);
 da=cap(da,-yawMax,yawMax);db=cap(db,-pitchMax,pitchMax);
 const pts=[];for(const dx of [-yawMax,0,yawMax])for(const dy of [-pitchMax,0,pitchMax]){
  for(const x of [-5.62,5.62])for(const y of [-.05,2.30])for(const z of [-1.32,1.32])pts.push(raw([x,y,z],A+dx,B+dy));
  for(const x of [-4.15,0,4.15])pts.push(raw([x,0,1.79],A+dx,B+dy));
 }
 const xs=pts.map(v=>v[0]),ys=pts.map(v=>v[1]),loX=Math.min(...xs),hiX=Math.max(...xs),loY=Math.min(...ys),hiY=Math.max(...ys);
 const bx=Math.max(18,Math.min(38,W*.03)),by=Math.max(15,Math.min(25,H*.04));S=Math.min((W-2*bx)/(hiX-loX),(H-2*by)/(hiY-loY));mx=(loX+hiX)/2;my=(loY+hiY)/2;
}
const meshCache=new Map();
function meshFor(w,h,d,b){
 const key=[w,h,d,b].join('|');if(meshCache.has(key))return meshCache.get(key);
 const half=[w/2,h/2,d/2],inner=half.map(v=>v-b),vs=[],faces=[],ids=new Map();
 const vertex=p=>{const k=p.join('|');if(!ids.has(k)){ids.set(k,vs.length);vs.push(p)}return ids.get(k)};
 const face=(pp,n,kind)=>faces.push({ids:pp.map(vertex),n:unit(n),kind});
 for(let a=0;a<3;a++)for(const sa of [-1,1]){
  const axes=[0,1,2].filter(k=>k!==a),n=[0,0,0];n[a]=sa;
  face([[-1,-1],[1,-1],[1,1],[-1,1]].map(([u,v])=>{let p=[0,0,0];p[a]=sa*half[a];p[axes[0]]=u*inner[axes[0]];p[axes[1]]=v*inner[axes[1]];return p}),n,0);
 }
 if(b>0){
  for(let a=0;a<3;a++)for(let j=a+1;j<3;j++)for(const sa of [-1,1])for(const sb of [-1,1]){
   const c=3-a-j,n=[0,0,0];n[a]=sa;n[j]=sb;
   const point=(which,s)=>{let p=[0,0,0];p[a]=sa*(which===a?half[a]:inner[a]);p[j]=sb*(which===j?half[j]:inner[j]);p[c]=s*inner[c];return p};
   face([point(a,-1),point(a,1),point(j,1),point(j,-1)],n,1);
  }
  for(const sx of [-1,1])for(const sy of [-1,1])for(const sz of [-1,1]){
   const s=[sx,sy,sz];face([0,1,2].map(a=>s.map((v,k)=>v*(k===a?half[k]:inner[k]))),s,2);
  }
 }
 const m={vs,faces};meshCache.set(key,m);return m;
}
 function resize(){const w=stage.clientWidth,h=stage.clientHeight;if(w<10||h<10)return false;const d=Math.min(window.devicePixelRatio||1,2,Math.sqrt(1500000/(w*h))),pw=Math.max(1,Math.floor(w*d)),ph=Math.max(1,Math.floor(h*d));if(w!==W||h!==H){W=w;H=h;fit()}if(cv.width!==pw||cv.height!==ph){cv.width=pw;cv.height=ph}ctx.setTransform(pw/W,0,0,ph/H,0,0);return true;}
 function path(p){ctx.beginPath();p.forEach((v,i)=>i?ctx.lineTo(v[0],v[1]):ctx.moveTo(v[0],v[1]));ctx.closePath()}
 function poly(p,fill,edge){path(p.map(project));ctx.fillStyle=fill;ctx.fill();if(edge){ctx.strokeStyle=edge;ctx.lineWidth=.7;ctx.stroke()}}
 function line(a,b,c,w=1){const p=project(a),q=project(b);ctx.beginPath();ctx.moveTo(p[0],p[1]);ctx.lineTo(q[0],q[1]);ctx.strokeStyle=c;ctx.lineWidth=w;ctx.stroke()}
 function draw(){
  if(broken||suspended||document.hidden||!visible||modalOpen)return;
  if(forced.matches){settle();cv.hidden=true;fb.hidden=false;controls.hidden=true;if(play)play.hidden=true;if(timeline)timeline.hidden=true;return}
  try{if(!resize())return;if(!colors)colors=palette();const c=colors,faceList=[];updateCamera();
function box(x,y,z,w,h,d,col,opacity=1,bevel,tilt=0){
 const small=Math.min(w,h,d),wanted=bevel===undefined?((w>.6||d>.6)&&small>.095?Math.min(.067,small*.24):0):cap(bevel,0,small*.42),b=wanted*S>=.85?wanted:0;
 const mesh=meshFor(w,h,d,b),ct=Math.cos(tilt),st=Math.sin(tilt);
 const turn=v=>[v[0],v[1]*ct-v[2]*st,v[1]*st+v[2]*ct];
 const cp=mesh.vs.map(v=>{const q=turn(v);return camera([q[0]+x,q[1]+y,q[2]+z])}),sp=cp.map(projectCam);
 for(const f of mesh.faces){
  const nw=turn(f.n),nc=camera(nw),center=[0,0,0];for(const i of f.ids)for(let k=0;k<3;k++)center[k]+=cp[i][k]/f.ids.length;
  const view=unit([-center[0],-center[1],28-center[2]]);if(dot(nc,view)<.004)continue;
  const hLight=unit(lightView.map((n,k)=>n+view[k])),isMetal=col===c.metal||col===c.file;
  const spec=(isMetal?.23:.12)*Math.pow(Math.max(0,dot(nc,hLight)),18),diff=.59+.46*Math.max(0,dot(nw,light))+(nw[1]>.9?.045:0);
  const shaded=col.map(v=>cap(v*diff+(255-v)*spec,0,255));const p=f.ids.map(i=>sp[i]);
  const xx=p.map(v=>v[0]),yy=p.map(v=>v[1]),x0=Math.min(...xx),x1=Math.max(...xx),y0=Math.min(...yy),y1=Math.max(...yy);
  const area=(x1-x0)*(y1-y0),shine=f.kind===0&&area>Math.max(900,W*H*.006);
  faceList.push({p,depth:center[2],col:rgb(shaded),lo:rgb(shaded,.92),hi:rgb(shaded,1.065),edge:rgb(shaded,f.kind===0?.88:.99),opacity,shine,area,kind:f.kind,bounds:[x0,y0,x1,y1]});
 }
}
   ctx.clearRect(0,0,W,H);
   // Draw the physical workbench using the same projected world as the modules.
   for(let x=-6;x<=6;x+=.75)line([x,-.075,-2.3],[x,-.075,2.3],aColor(c.rail,c.dark?.15:.16),.6);
   for(let z=-2.25;z<=2.25;z+=.75)line([-6,-.075,z],[6,-.075,z],aColor(c.rail,c.dark?.15:.16),.6);
   for(const z of [-1.5,1.5])line([-5.6,.012,z],[5.6,.012,z],rgb(c.rail,.73),.7);
   for(const x of [-5.6,5.6])line([x,.012,-1.5],[x,.012,1.5],rgb(c.rail,.73),.7);
   poly([[-5.65,0,-1.37],[5.65,0,-1.37],[5.65,0,1.37],[-5.65,0,1.37]],rgb(c.floor),rgb(c.rail));
   for(let x=-3;x<=3;x+=1.5)line([x,.005,-1.37],[x,.005,1.37],rgb(c.rail,.67),.6);
   const activeX=-4.15+step*4.15, f=step===1?1.45:1.29;
   poly([[activeX-f,.018,-1.18],[activeX+f,.018,-1.18],[activeX+f,.018,1.18],[activeX-f,.018,1.18]],aColor(c.accent,c.dark?.11:.10),rgb(c.accent,energy));
   for(const x of [-2.98,-1.28,1.28,2.97]){line([x,.03,-.23],[x,.03,.23],rgb(c.rail,1.12),1.7)}
   for(const z of [-.17,.17]){line([-2.97,.018,z],[-1.28,.018,z],rgb(step===1?c.accent:c.rail),step===1?2:1.15);line([1.28,.018,z],[2.89,.018,z],rgb(step===1?c.accent:c.rail),step===1?2:1.15)}
// Physical contact shadows and the machined, layered source and destination docks.
for(const [x,z,w,d] of [[-4.15,0,2.50,1.93],[0,0,2.83,2.13],[4.15,0,2.59,2.00]]){
 for(let k=1;k>=0;k--){const b=.12*k,l=x-w/2-b,r=x+w/2+b,n=z-d/2-b,f=z+d/2+b,e=.12;
  poly([[l+e,.007,n],[r-e,.007,n],[r,.007,n+e],[r,.007,f-e],[r-e,.007,f],[l+e,.007,f],[l,.007,f-e],[l,.007,n+e]],aColor([0,0,0],c.dark?.13:.055));
 }
}
if(step===1){for(const p of pos){if(p[0]>-3.0&&p[0]<3.0){const x=p[0]+p[1]*.10,z=p[2]-p[1]*.06,r=.17+p[1]*.045;const ellipse=Array.from({length:8},(_,i)=>[x+Math.cos(i*Math.PI/4)*r,.009,z+Math.sin(i*Math.PI/4)*r*.72]);poly(ellipse,aColor([0,0,0],c.dark?.23:.12));}}}
box(-4.15,.12,0,2.43,.24,1.96,c.graphite,1,.074);
box(-4.15,.265,0,2.34,.09,1.87,c.metal,1,.032);
for(let j=0;j<3;j++){
 const y=.45+j*.36,w=2.08-.035*j;
 box(-4.15,y,0,w,.30,1.66,c.metal,1,.068);
 box(-4.15,y-.057,.84,w-.20,.093,.035,c.graphite,1,.014);
 box(-4.15,y+.052,.84,w-.24,.025,.022,c.file,1,0);
 for(let k=0;k<4;k++)box(-4.47+k*.24,y-.056,.866,.13,.034,.018,c.rail,1,.004);
 box(-4.89,y-.055,.87,.105,.083,.033,j===2&&step===0?c.accent:c.rail,1,.018);
}
box(-4.15,1.39,0,2.12,.13,1.72,c.graphite,1,.041);
box(-4.15,1.475,0,2.02,.04,1.56,c.case,1,.014);
box(-4.15,1.51,-.73,1.84,.028,.08,step===0?c.accent:c.rail,1,.008);
box(0,.12,0,2.70,.24,2.16,c.graphite,1,.08);
box(0,.30,0,2.53,.14,2.02,c.metal,1,.045);
box(0,.47,0,2.37,.22,1.86,c.graphite,1,.05);
box(0,.62,0,2.14,.08,1.63,c.case,1,.022);
box(0,.72,0,1.89,.10,.62,c.base,1,.033);
box(0,.794,0,1.77,.036,.50,step===1?c.accent:c.rail,1,.011);
for(const z of [-.74,.74]){
 box(0,.85,z,2.32,.39,.42,c.graphite,1,.073);
 box(0,1.061,z,2.15,.065,.31,c.metal,1,.021);
 box(0,1.109,z,1.89,.025,.13,step===1?c.accent:c.case,1,.008);
 for(let k=0;k<5;k++)box(-.76+k*.38,.94,z+(z>0?.215:-.215),.14,.08,.025,c.rail,1,.009);
}
for(let k=0;k<6;k++)for(const z of [-.42,.42])box(-.83+k*.33,.67,z,.14,.055,.105,c.metal,1,.01);
for(let k=0;k<5;k++)box(-.81+k*.4,.48,.943,.16,.048,.022,c.rail,1,.007);
box(4.15,.13,0,2.54,.26,2.02,c.base,1,.08);
box(4.15,.30,0,2.40,.095,1.88,c.graphite,1,.028);
box(4.15,.365,0,2.13,.035,1.44,c.case,1,.013);
for(const z of [-.93,.93]){box(4.15,.42,z,2.53,.23,.18,c.metal,1,.045);box(4.15,.55,z,2.38,.035,.12,c.file,1,.009)}
box(5.32,.42,0,.19,.23,1.72,c.metal,1,.044);
box(4.15,.557,.93,1.62,.028,.08,step===2?c.accent:c.rail,1,.007);
for(let k=0;k<4;k++)box(3.49+k*.44,.419,.102+0.865,.15,.040,.019,c.rail,1,.005);
// Two physical lanes follow the moving file fragments.
if(step===1){for(const [i,p] of pos.entries()){
  if(p[0]>-2.98&&p[0]<2.98){
    const lane=i%2?.20:-.20,start=Math.max(-2.97,p[0]-.66),end=Math.min(2.95,p[0]+.11);
    line([start,.042,lane],[end,.042,lane],rgb(c.accent,energy),2.5);
    line([p[0]-.48,p[1]-.09,p[2]],[p[0]-.14,p[1]-.09,p[2]],rgb(c.accent,.90),1.9);
  }
}}
if(alpha>.005)for(const [i,p] of pos.entries()){
 const tilt=step===1&&autoplay?.15*Math.sin(Math.PI*sat((p[0]+3.2)/6.4)):0;
 const marker=step===1||i%4===0?c.accent:c.rail;
 box(p[0],p[1],p[2],.38,.15,.34,c.file,alpha,.031,tilt);
 box(p[0]-.10,p[1]+.086*Math.cos(tilt),p[2]+.086*Math.sin(tilt),.075,.025,.23,marker,alpha,.007,tilt);
}
faceList.filter(f=>f.shine).sort((a,b)=>b.area-a.area).slice(gradientLimit).forEach(f=>f.shine=false);
faceList.sort((a,b)=>a.depth-b.depth).forEach(f=>{
 ctx.globalAlpha=f.opacity;path(f.p);let paint=f.col;
 if(f.shine&&typeof ctx.createLinearGradient==='function'){
  const [x0,y0,x1,y1]=f.bounds,g=ctx.createLinearGradient(x0,y0,x1,y1);g.addColorStop(0,f.hi);g.addColorStop(.52,f.col);g.addColorStop(1,f.lo);paint=g;
 }
 ctx.fillStyle=paint;ctx.fill();ctx.strokeStyle=f.edge;ctx.lineWidth=f.kind===0?.40:.30;ctx.stroke();
});ctx.globalAlpha=1;
const labelSize=Math.max(11,Math.min(16,W/46));ctx.font='600 '+labelSize+'px system-ui,sans-serif';ctx.textAlign='center';ctx.textBaseline='middle';
['分享来源','本机引擎','本地文件'].forEach((s,i)=>{
 const x=-4.15+i*4.15,p=project([x,0,1.79]),on=i===step;
 if(on)line([x,.01,1.19],[x,.01,1.78],rgb(c.accent,energy),1.3);
 const tw=typeof ctx.measureText==='function'?ctx.measureText(s).width:s.length*labelSize,w=tw+14,h=labelSize+9,left=cap(p[0]-w/2,3,Math.max(3,W-w-3)),top=cap(p[1]+6-h/2,3,Math.max(3,H-h-3));
 ctx.beginPath();if(typeof ctx.roundRect==='function')ctx.roundRect(left,top,w,h,Math.min(5,h/4));else{ctx.moveTo(left,top);ctx.lineTo(left+w,top);ctx.lineTo(left+w,top+h);ctx.lineTo(left,top+h);ctx.closePath()}
 ctx.fillStyle=rgb(c.dark?c.graphite:c.floor);ctx.fill();ctx.strokeStyle=rgb(on?c.accent:c.rail,on?energy:.75);ctx.lineWidth=on?1.05:.55;ctx.stroke();ctx.fillStyle=rgb(on?c.accent:c.ink);ctx.fillText(s,left+w/2,top+h/2);
});
   cv.hidden=false;fb.hidden=true;controls.hidden=false;if(play)play.hidden=reduce.matches||!hasIO;if(timeline)timeline.hidden=false;syncTimeline();
  }catch(_){broken=true;settle();cv.hidden=true;fb.hidden=false;controls.hidden=true;if(play)play.hidden=true;if(timeline)timeline.hidden=true}
 }
function active(){return hasIO&&visible&&!document.hidden&&!reduce.matches&&!forced.matches&&!broken&&!suspended&&!modalOpen}
let lastTime=-1;function syncTimeline(){if(!scrub)return;const sample=Math.round(clock/100)*100;if(sample===lastTime)return;lastTime=sample;scrub.value=String(Math.min(CYCLE-1,Math.round(clock)));if(timeLabel)timeLabel.textContent=(sample/1000).toFixed(1)+' / 2.8 s';}
function syncPlay(){if(play){play.textContent=autoplay?'暂停演示':'播放演示';play.setAttribute('aria-pressed',autoplay?'true':'false');play.setAttribute('aria-label','自动播放传输示意')}status.setAttribute('aria-live',autoplay?'off':'polite')}
function setPhase(i,force=false){if(step===i&&!force)return;step=i;buttons.forEach((b,k)=>b.setAttribute('aria-pressed',k===i?'true':'false'));status.textContent=steps[i]}
function stop(snap=true){if(raf)cancelAnimationFrame(raf);raf=0;lastTick=lastPaint=0;if(moving&&snap){pos=copy(manualTarget||layout[step]);alpha=1}moving=false;ta=tb=0}
function settle(){stop(true)}
const smooth=t=>t*t*(3-2*t),sat=t=>cap(t,0,1);
function packet(i,time){
 const u=sat((time-Math.floor(i/2)*112-(i%2)*32)/920),e=smooth(u),a=layout[0][i],b=layout[2][i],lane=i%2?.20:-.20,x=mix(a[0],b[0],e);
 const depart=smooth(sat((x+2.90)/.95)),land=smooth(sat((x-2.99)/(b[0]-2.99)));
 let y=mix(a[1],1.43,depart)+.05*Math.sin(Math.PI*sat((x+2.1)/4.2)),z=mix(a[2],lane,smooth(sat(u/.30)));
 return[x,mix(y,b[1],land),mix(z,b[2],land)];
}
function model(t){
 if(t<PARSE){setPhase(0);alpha=sat(t/135);pos=layout[0].map((p,i)=>[p[0],p[1]+.12*Math.sin(Math.PI*sat((t-i*13)/PARSE)),p[2]])}
 else if(t<PARSE+TRANSFER){setPhase(1);alpha=1;pos=layout[1].map((_,i)=>packet(i,t-PARSE))}
 else{setPhase(2);pos=copy(layout[2]);alpha=sat((CYCLE-t)/185)}
 energy=.92+.08*Math.sin(t*2*Math.PI/850);
}
function queue(){if(active()&&!raf&&(autoplay||moving))raf=requestAnimationFrame(frame)}
function budget(ms){const cost=cap(ms,0,100);paintEMA=paintSamples?paintEMA+.14*(cost-paintEMA):cost;paintSamples++;if(paintSamples<8)return;if(paintEMA>26){paintEvery=62;gradientLimit=8;calm=0}else if(paintEMA>15&&paintEvery<41){paintEvery=41;gradientLimit=12;calm=0}else if(paintEMA>8){calm=0}else if(++calm>=90){if(paintEvery>41){paintEvery=41;gradientLimit=12}else{paintEvery=31;gradientLimit=18}calm=0}}
function frame(now){
 raf=0;if(!active()){settle();return}
 if(lastPaint&&now-lastPaint<paintEvery){queue();return}
 const dt=lastTick?Math.max(0,now-lastTick):0;lastTick=lastPaint=now;
 if(autoplay){clock=(clock+dt)%CYCLE;model(clock);const orbit=clock*2*Math.PI/CYCLE;da+=((.16*Math.sin(orbit)*yawMax/.26+ta)-da)*.32;db+=((.075*Math.cos(orbit)*pitchMax/.15+tb)-db)*.32;da=cap(da,-yawMax,yawMax);db=cap(db,-pitchMax,pitchMax)}
 else if(moving){manualAt+=dt;let done=true;pos=from.map((p,i)=>{const t=sat(manualAt/340),e=smooth(t);if(t<1)done=false;return p.map((v,k)=>mix(v,(manualTarget||layout[step])[i][k],e)+(k===1?Math.sin(Math.PI*e)*.46:0))});if(done){moving=false;pos=copy(manualTarget||layout[step])}}
 const begin=performance.now();draw();if(!broken)budget(performance.now()-begin);queue();
}
function choose(i){
 const target=i===1?layout[1].map((_,k)=>packet(k,650)):layout[i];
 autoplay=false;stop(false);syncPlay();from=copy(pos);setPhase(i,true);clock=[150,PARSE+650,PARSE+TRANSFER][i];alpha=1;energy=1;
 manualTarget=target;if(active()){manualAt=0;moving=true;queue()}else{pos=copy(target);draw()}
}
buttons.forEach((b,i)=>{b.addEventListener('click',()=>choose(i));b.addEventListener('focus',()=>{if(autoplay&&b.matches(':focus-visible')){autoplay=false;stop(false);syncPlay();draw()}})});

if(scrub){scrub.addEventListener('focus',()=>{if(autoplay&&scrub.matches(':focus-visible')){autoplay=false;stop(false);syncPlay()}});scrub.addEventListener('input',()=>{autoplay=false;stop(false);syncPlay();clock=cap(Number(scrub.value)||0,0,CYCLE-1);model(clock);alpha=1;lastTime=-1;draw()});}
if(play)play.addEventListener('click',()=>{if(autoplay){autoplay=false;stop(false);syncPlay();draw()}else if(!reduce.matches&&!forced.matches&&hasIO){autoplay=true;stop(false);syncPlay();if(active())queue()}});
stage.addEventListener('pointermove',e=>{if(!active()||!autoplay||!fine.matches||e.pointerType!=='mouse')return;const r=stage.getBoundingClientRect();if(r.width<1||r.height<1)return;ta=cap((e.clientX-r.left)/r.width-.5,-.5,.5)*.18*yawMax/.26;tb=cap((e.clientY-r.top)/r.height-.5,-.5,.5)*-.12*pitchMax/.15});
stage.addEventListener('pointerleave',()=>{ta=tb=0});stage.addEventListener('pointercancel',()=>{ta=tb=0});
function resume(){if(!visible||document.hidden||suspended||modalOpen)return;draw();queue()}
if(hasIO)new IntersectionObserver(entries=>{const e=entries[entries.length-1];visible=e.isIntersecting&&e.intersectionRatio>=.15;if(!visible)settle();else resume()},{threshold:[0,.15]}).observe(stage);
if(typeof ResizeObserver==='function')new ResizeObserver(()=>draw()).observe(stage);window.addEventListener('resize',draw,{passive:true});
function preference(){
 if(reduce.matches||forced.matches){autoplay=false;settle();pos=copy(layout[step]);alpha=1;energy=1;da=db=0;syncPlay();draw()}
 else{ta=tb=0;syncPlay();resume()}
}
[reduce,forced,fine].forEach(m=>{if(m.addEventListener)m.addEventListener('change',preference);else if(m.addListener)m.addListener(preference)});
document.addEventListener('visibilitychange',()=>{settle();if(!document.hidden)resume()});function modalChange(){const next=dialogs.some(d=>d.open);if(next===modalOpen)return;modalOpen=next;if(next)settle();else resume()}if(typeof MutationObserver==='function'&&dialogs.length){const mo=new MutationObserver(modalChange);dialogs.forEach(d=>mo.observe(d,{attributes:true,attributeFilter:['open']}))}dialogs.forEach(d=>{d.addEventListener('close',modalChange);d.addEventListener('toggle',modalChange)});document.addEventListener('yunget:dialogchange',modalChange);window.addEventListener('pagehide',()=>{suspended=true;settle()});window.addEventListener('pageshow',()=>{suspended=false;resume()});
if(typeof MutationObserver==='function')new MutationObserver(()=>{colors=null;draw()}).observe(document.documentElement,{attributes:true,attributeFilter:['data-theme','data-yun-theme','data-yun-appearance']});syncPlay();if(!hasIO)draw();

}
function init(){document.querySelectorAll('[data-hero-scene]').forEach(mount)}
if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',init,{once:true});else init();
})();
