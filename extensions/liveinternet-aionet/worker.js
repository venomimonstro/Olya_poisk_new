importScripts("robots.js");
const LIMIT=1000000,DB="aionet-li-v2";
function openDB(){return new Promise((resolve,reject)=>{const q=indexedDB.open(DB,1);q.onupgradeneeded=()=>{const db=q.result;db.createObjectStore("domains");db.createObjectStore("meta")};q.onsuccess=()=>resolve(q.result);q.onerror=()=>reject(q.error)})}
function result(q){return new Promise((resolve,reject)=>{q.onsuccess=()=>resolve(q.result);q.onerror=()=>reject(q.error)})}
async function collect(rows){
 const db=await openDB();
 try{return await new Promise((resolve,reject)=>{
  const tx=db.transaction(["domains","meta"],"readwrite"),s=tx.objectStore("domains"),m=tx.objectStore("meta");
  let count=0,added=0,i=0;const q=m.get("count");
  q.onsuccess=()=>{count=q.result||0;step()};
  function step(){if(i>=rows.length||count>=LIMIT){m.put(count,"count");return}
   const host=rows[i++],r=s.get(host);r.onsuccess=()=>{if(r.result===undefined){s.add(1,host);count++;added++}step()}
  }
  tx.oncomplete=()=>resolve({count,added});tx.onerror=()=>reject(tx.error);tx.onabort=()=>reject(tx.error||Error("storage aborted"));
 })}finally{db.close()}
}
async function total(){const db=await openDB();try{return (await result(db.transaction("meta").objectStore("meta").get("count")))||0}finally{db.close()}}
chrome.action.onClicked.addListener(()=>chrome.tabs.create({url:chrome.runtime.getURL("dashboard.html")}));
chrome.runtime.onMessage.addListener((msg,sender,reply)=>{
 const own=sender.url?.startsWith(chrome.runtime.getURL("dashboard.html"));
 let rating=false;try{const u=new URL(sender.url);rating=u.protocol==="https:"&&["www.liveinternet.ru","liveinternet.ru"].includes(u.hostname)&&u.pathname.startsWith("/rating/")}catch{}
 if(!own&&!rating)return;
 (async()=>{
  if(rating&&["autoStart","autoStatus","autoStop","autoAdvance"].includes(msg.kind))return autoControl(msg,sender);
  if(msg.kind==="count")return {count:await total()};
  if(msg.kind==="capture"&&rating&&Array.isArray(msg.hosts)&&msg.hosts.length<=1000){
   const rows=[...new Set(msg.hosts.filter(h=>typeof h==="string"&&/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.(?:ru|su|xn--p1ai)$/.test(h)&&!["liveinternet.ru","yadro.ru"].includes(h)))];
   if(!rows.length)throw Error("Нет распознанных доменов");
   return await collect(rows);
  }
  throw Error("Недопустимая операция");
 })().then(v=>reply({ok:true,...v}),e=>reply({ok:false,error:String(e.message||e)}));return true;
});

async function autoControl(msg,sender){
 const tab=sender.tab?.id;if(!Number.isInteger(tab))throw Error("Вкладка недоступна");
 const key="auto:"+tab,now=new URL(sender.url),scope=now.origin+now.pathname.replace(/index\.html$/,"");
 let state=(await chrome.storage.session.get(key))[key];
 if(msg.kind==="autoStop"){await chrome.storage.session.remove(key);return {active:false}}
 if(msg.kind==="autoStart"){
  // Only one sequential collection tab at once. No retries, proxy or
  // access-control bypass. Rules are cached for this browser session.
  const all=await chrome.storage.session.get(null);for(const [k,v] of Object.entries(all)){if(k.startsWith("auto:")&&k!==key&&v?.active)throw Error("Остановите автосбор в другой вкладке")}
  const r=await fetch(now.origin+"/robots.txt",{credentials:"omit",redirect:"error",cache:"no-store",signal:AbortSignal.timeout(10000)});
  if(!r.ok&&r.status!==404)throw Error("robots.txt недоступен: HTTP "+r.status);
  const raw=r.status===404?"":await r.text(),policy=AionetRobots.parse(raw);
  if(!AionetRobots.permits(policy.rules,now.href))throw Error("Автосбор запрещён robots.txt");
  state={active:true,scope,rules:policy.rules,delay:policy.delay,pages:0,last:"",lastContent:"",seenAt:0};
  await chrome.storage.session.set({[key]:state});return {active:true,delay:state.delay,pages:0}
 }
 if(!state?.active)return {active:false};
 if(state.scope!==scope){await chrome.storage.session.remove(key);return {active:false,reason:"Категория или период изменились"}}
 if(msg.kind==="autoStatus")return {active:true,delay:state.delay,pages:state.pages};
 if(msg.kind==="autoAdvance"){
  const next=new URL(String(msg.next||""),now),page=Number(now.searchParams.get("page")||1);
  if(next.origin+next.pathname.replace(/index\.html$/,"")!==scope||next.hash||[...next.searchParams.keys()].length!==1||next.searchParams.get("page")!==String(page+1)||!AionetRobots.permits(state.rules,next.href)||state.pages>=2000||state.last===now.href||state.lastContent===msg.signature||typeof msg.signature!=="string"||msg.signature.length>100000){
   await chrome.storage.session.remove(key);return {active:false,reason:"Следующая страница отсутствует, повторяется или запрещена"}
  }
  state.last=now.href;state.lastContent=msg.signature;state.pages++;state.seenAt=Date.now();await chrome.storage.session.set({[key]:state});
  return {active:true,delay:state.delay,pages:state.pages,next:next.href}
 }
 throw Error("Недопустимая операция");
}
chrome.tabs.onRemoved.addListener(tab=>{chrome.storage.session.remove("auto:"+tab)});
