const $=id=>document.getElementById(id),fmt=n=>n.toLocaleString("ru-RU");
async function refresh(){try{const r=await chrome.runtime.sendMessage({kind:"count"});if(!r.ok)throw Error(r.error);$("count").textContent=fmt(r.count);$("progress").value=r.count}catch(e){$("status").textContent=e.message}}
$("refresh").onclick=refresh;
$("export").onclick=async()=>{
 const b=$("export");b.disabled=true;
 let db;
 try{
  const size=Number($("size").value),part=Number($("part").value);if(![50000,100000,1000000].includes(size)||!Number.isSafeInteger(part)||part<1||part>Math.ceil(1000000/size))throw Error("Неверный номер части");
  db=await new Promise((resolve,reject)=>{const q=indexedDB.open("aionet-li-v2",1);q.onupgradeneeded=()=>{q.result.createObjectStore("domains");q.result.createObjectStore("meta")};q.onsuccess=()=>resolve(q.result);q.onerror=()=>reject(q.error)});
  const chunks=[];let lines=[],n=0,skip=(part-1)*size;
  await new Promise((resolve,reject)=>{const tx=db.transaction("domains"),q=tx.objectStore("domains").openKeyCursor();let first=true;
   q.onsuccess=()=>{const c=q.result;if(!c||n>=size){if(lines.length)chunks.push(lines.join("\n")+"\n");resolve();return}
    if(first&&skip){first=false;c.advance(skip);return}first=false;
    lines.push(c.key);n++;if(lines.length>=10000){chunks.push(lines.join("\n")+"\n");lines=[];$("status").textContent="Экспорт "+fmt(n); }c.continue();
   };q.onerror=()=>reject(q.error);
  });
  if(!n)throw Error("В этой части нет доменов");
  const u=URL.createObjectURL(new Blob(chunks,{type:"text/plain;charset=utf-8"})),a=document.createElement("a");a.href=u;a.download="aionet-liveinternet-"+part+"-"+n+".txt";a.click();setTimeout(()=>URL.revokeObjectURL(u),30000);$("status").textContent="Экспортировано "+fmt(n)+" доменов";
 }catch(e){$("status").textContent=e.message}finally{if(db)db.close();b.disabled=false}
};refresh();