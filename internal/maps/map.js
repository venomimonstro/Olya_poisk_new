(()=>{"use strict";
const map=document.getElementById("map"),c=document.getElementById("canvas"),ctx=c.getContext("2d"),form=document.getElementById("filter"),status=document.getElementById("map-status");
const base=document.getElementById("basemap"),ground=base.getContext("2d"),scaleEl=document.getElementById("map-scale"),style=document.getElementById("map-style");
if(!ctx||!ground)return;
try{if(localStorage.getItem("aionet-map-style")==="original")style.value="original"}catch{}
function applyStyle(){map.classList.toggle("map-original",style.value==="original");try{localStorage.setItem("aionet-map-style",style.value)}catch{}}
style.addEventListener("change",applyStyle);applyStyle();
const maxLat=85.05112878,clamp=(v,a,b)=>Math.max(a,Math.min(b,v)),wrap=x=>((x%1)+1)%1;
const merc=(lat,lon)=>{const r=clamp(lat,-maxLat,maxLat)*Math.PI/180;return {x:wrap((lon+180)/360),y:clamp((1-Math.asinh(Math.tan(r))/Math.PI)/2,0,1)}};
const inverse=(x,y)=>({lon:wrap(x)*360-180,lat:Math.atan(Math.sinh(Math.PI*(1-2*clamp(y,0,1))))*180/Math.PI});
let origin=merc(+map.dataset.lat,+map.dataset.lon),center={...origin},radius=+map.dataset.radius,zoom=clamp(Math.floor(Math.log2(40075016*Math.cos(+map.dataset.lat*Math.PI/180)/Math.max(radius*3,300)/256*500)),3,18);
const local=map.dataset.tiles==="true",osm=map.dataset.osm==="true",tiles=local||osm,cache=new Map(),points=[...document.querySelectorAll("#places article")].map(el=>({el,id:el.dataset.id,category:el.dataset.category,...merc(+el.dataset.lat,+el.dataset.lon)}));
let clusters=[],drag=null,scheduled=false,selected="";
function refresh(){if(!scheduled){scheduled=true;requestAnimationFrame(()=>{scheduled=false;draw()})}}
function point(x,y,w,h,scale){let dx=x-center.x;dx-=Math.round(dx);return{x:w/2+dx*scale,y:h/2+(y-center.y)*scale}}
function draw(){
 const w=Math.max(1,Math.min(1600,map.clientWidth)),h=Math.max(1,Math.min(800,map.clientHeight));
 if(c.width!==w)c.width=w;if(c.height!==h)c.height=h;if(base.width!==w)base.width=w;if(base.height!==h)base.height=h;
 ctx.clearRect(0,0,w,h);
 const n=2**zoom,s=n*256,ox=center.x*s-w/2,oy=center.y*s-h/2;
 ground.fillStyle="#eeefeb";ground.fillRect(0,0,w,h);
 if(tiles){
  let visible=0;for(let ty=Math.floor(oy/256);ty<=Math.floor((oy+h)/256);ty++){if(ty<0||ty>=n)continue;for(let tx=Math.floor(ox/256);tx<=Math.floor((ox+w)/256);tx++){
   if(++visible>64)break;
   const x=((tx%n)+n)%n,key=zoom+"/"+x+"/"+ty;
   let im=cache.get(key);
   if(!im){if(cache.size>=96)cache.delete(cache.keys().next().value);im=new Image();cache.set(key,im);im.referrerPolicy=local?"no-referrer":"strict-origin-when-cross-origin";im.onload=refresh;im.onerror=()=>{status.textContent="Подложка временно недоступна. Поиск организаций остаётся доступным."};im.src=local?"/maps/tiles/"+key+".png":"https://tile.openstreetmap.org/"+key+".png"}
   if(im.complete&&im.naturalWidth===256&&im.naturalHeight===256)ground.drawImage(im,tx*256-ox,ty*256-oy,256,256);
  }}
 }
 const at=inverse(origin.x,origin.y),p0=point(origin.x,origin.y,w,h,s),metersPerPixel=40075016*Math.cos(at.lat*Math.PI/180)/s;
 // The search area is a restrained outline, not a blue wash over the streets.
 const rr=radius/metersPerPixel;if(rr<Math.max(w,h)*3){ctx.save();ctx.setLineDash([5,7]);ctx.lineWidth=1;ctx.strokeStyle="#3474cc66";ctx.beginPath();ctx.arc(p0.x,p0.y,rr,0,Math.PI*2);ctx.stroke();ctx.restore()}
 const mpp=40075016*Math.cos(inverse(center.x,center.y).lat*Math.PI/180)/s;
 const target=90*mpp,unit=10**Math.floor(Math.log10(target)),distance=([1,2,5,10].filter(n=>n*unit<=target).pop()||1)*unit;
 scaleEl.style.width=Math.max(24,Math.round(distance/mpp))+"px";scaleEl.textContent=distance>=1000?(distance/1000)+" км":Math.round(distance)+" м";
 const groups=new Map();
 for(const p of points){const q=point(p.x,p.y,w,h,s);if(q.x<0||q.y<0||q.x>w||q.y>h)continue;const key=Math.floor(q.x/40)+":"+Math.floor(q.y/40);let g=groups.get(key);if(!g){g={x:0,y:0,items:[]};groups.set(key,g)}g.x+=q.x;g.y+=q.y;g.items.push(p)}
 clusters=[...groups.values()].map(g=>({x:g.x/g.items.length,y:g.y/g.items.length,items:g.items}));
 for(const g of clusters){
  const active=g.items.some(p=>p.id===selected),color=active?"#1748a8":"#2468df";ctx.save();ctx.shadowColor="#183a702e";ctx.shadowBlur=7;ctx.shadowOffsetY=2;ctx.lineWidth=2;ctx.strokeStyle="#fff";ctx.fillStyle=color;
  ctx.beginPath();if(g.items.length>1){ctx.arc(g.x,g.y,18,0,Math.PI*2)}else{ctx.moveTo(g.x,g.y+8);ctx.bezierCurveTo(g.x-6,g.y+1,g.x-13,g.y-5,g.x-13,g.y-14);ctx.arc(g.x,g.y-14,13,Math.PI,0);ctx.bezierCurveTo(g.x+13,g.y-5,g.x+6,g.y+1,g.x,g.y+8);ctx.closePath()}ctx.fill();ctx.shadowColor="transparent";ctx.stroke();ctx.fillStyle="#fff";ctx.textAlign="center";ctx.textBaseline="middle";ctx.font="600 12px system-ui";if(g.items.length>1){ctx.fillText(String(g.items.length),g.x,g.y)}else{ctx.beginPath();ctx.arc(g.x,g.y-14,4,0,Math.PI*2);ctx.fill()}ctx.restore();
 }
}
function setZoom(d){zoom=clamp(zoom+d,3,18);refresh()}
c.addEventListener("wheel",e=>{e.preventDefault();setZoom(e.deltaY<0?1:-1)},{passive:false});
document.getElementById("plus").onclick=()=>setZoom(1);document.getElementById("minus").onclick=()=>setZoom(-1);
document.getElementById("city").onchange=e=>{if(!e.target.value)return;const option=e.target.selectedOptions[0],lat=Number(option.dataset.lat),lon=Number(option.dataset.lon);center=merc(lat,lon);form.elements.lat.value=lat;form.elements.lon.value=lon;status.textContent="Выбран новый центр. Выполните поиск.";refresh()};
document.getElementById("center").onclick=()=>{const p=inverse(center.x,center.y);form.elements.lat.value=p.lat.toFixed(6);form.elements.lon.value=p.lon.toFixed(6);document.getElementById("city").value="";form.requestSubmit()};
for(const p of points){p.el.querySelector(".show-place").onclick=()=>{center={x:p.x,y:p.y};selected=p.id;for(const x of points)x.el.classList.toggle("selected",x===p);refresh();if(window.innerWidth<720)map.scrollIntoView({block:"nearest"})}}
c.addEventListener("pointerdown",e=>{drag={x:e.clientX,y:e.clientY,ox:center.x,oy:center.y,moved:false};c.setPointerCapture(e.pointerId)});
c.addEventListener("pointermove",e=>{if(!drag)return;const dx=e.clientX-drag.x,dy=e.clientY-drag.y;if(Math.abs(dx)+Math.abs(dy)>5)drag.moved=true;if(!drag.moved)return;const s=256*2**zoom;center={x:wrap(drag.ox-dx/s),y:clamp(drag.oy-dy/s,0,1)};status.textContent="Карта перемещена. Для новой выдачи нажмите «Искать в центре карты».";refresh()});
c.addEventListener("pointerup",e=>{if(!drag)return;const moved=drag.moved;drag=null;if(moved)return;const rect=c.getBoundingClientRect(),x=(e.clientX-rect.left)*c.width/rect.width,y=(e.clientY-rect.top)*c.height/rect.height;const g=clusters.find(g=>Math.hypot(g.x-x,g.y-(g.items.length===1?12:0)-y)<=20);if(g){if(g.items.length>1&&zoom<18){center={x:g.items[0].x,y:g.items[0].y};setZoom(1)}else{const p=g.items[0];selected=p.id;for(const a of points)a.el.classList.toggle("selected",a===p);p.el.scrollIntoView({block:"center"});refresh()}}});
c.addEventListener("pointercancel",()=>{drag=null});window.addEventListener("resize",refresh);refresh();
})();