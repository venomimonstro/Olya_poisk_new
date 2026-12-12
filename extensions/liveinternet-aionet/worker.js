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
  if(msg.kind==="count")return {count:await total()};
  if(msg.kind==="capture"&&rating&&Array.isArray(msg.hosts)&&msg.hosts.length<=1000){
   const rows=[...new Set(msg.hosts.filter(h=>typeof h==="string"&&/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.(?:ru|su|xn--p1ai)$/.test(h)&&!["liveinternet.ru","yadro.ru"].includes(h)))];
   if(!rows.length)throw Error("Нет распознанных доменов");
   return await collect(rows);
  }
  throw Error("Недопустимая операция");
 })().then(v=>reply({ok:true,...v}),e=>reply({ok:false,error:String(e.message||e)}));return true;
});
