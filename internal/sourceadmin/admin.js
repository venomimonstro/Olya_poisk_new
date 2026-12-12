(() => {
 const table=document.getElementById("sources-table");if(!table)return;
 const rows=Array.from(table.querySelectorAll("tr[data-origin]"));
 const search=document.getElementById("source-filter"),status=document.getElementById("status-filter"),all=document.getElementById("select-visible"),count=document.getElementById("selection-count");
 const category=document.getElementById("category-filter"),region=document.getElementById("region-filter");
 for(const [select,key] of [[category,"category"],[region,"region"]]){for(const value of [...new Set(rows.map(r=>r.dataset[key]))].sort()){const o=document.createElement("option");o.value=value;o.textContent=value;select.append(o);}}
 const checkbox=row=>row.querySelector('input[name="selected"]');
 function update(){const visible=rows.filter(r=>!r.hidden),selected=rows.filter(r=>checkbox(r).checked);count.textContent="Выбрано: "+selected.length+" · показано: "+visible.length;all.checked=visible.length>0&&visible.every(r=>checkbox(r).checked);all.indeterminate=!all.checked&&visible.some(r=>checkbox(r).checked);}
 function filter(){const q=search.value.trim().toLowerCase();for(const row of rows){row.hidden=!(row.dataset.origin.toLowerCase().includes(q)&&(!status.value||row.dataset.approved===status.value)&&(!category.value||row.dataset.category===category.value)&&(!region.value||row.dataset.region===region.value));if(row.hidden)checkbox(row).checked=false;}update();}
 search.addEventListener("input",filter);status.addEventListener("change",filter);category.addEventListener("change",filter);region.addEventListener("change",filter);
 all.addEventListener("change",()=>{for(const r of rows){if(!r.hidden)checkbox(r).checked=all.checked;}update();});
 table.addEventListener("change",update);update();
})();
;(() => {
 const form=document.getElementById("mass-import-form");if(!form)return;
 const input=form.elements.origins,file=document.getElementById("import-file"),start=document.getElementById("import-start"),pause=document.getElementById("import-pause"),resume=document.getElementById("import-resume"),edit=document.getElementById("import-edit");
 const report=document.getElementById("import-report"),progress=document.getElementById("import-progress"),percent=document.getElementById("import-percent"),state=document.getElementById("import-state"),stats=document.getElementById("import-stats"),note=document.getElementById("import-note");
 file.parentElement.hidden=false;
 const MAX=100000,BATCH=500,MAX_BYTES=52*1024*1024;
 const labels={processed:"Обработано (после нормализации)",created:"Новых",existing:"Уже существуют",queued:"В очереди",deferred:"Ожидают свободной очереди",blocked:"Стоп-лист (новые)",other:"Прочие статусы"};
 const fmt=n=>Number(n).toLocaleString("ru-RU");
 let job=null,running=false,paused=false,reading=false;
 function show(message){report.hidden=false;state.textContent=message;}
 function render(){
  if(!job)return;
  progress.max=job.lines.length;progress.value=job.offset;
  percent.textContent=Math.floor(100*job.offset/job.lines.length)+"%";
  stats.replaceChildren();
  for(const [key,label] of Object.entries(labels)){const cell=document.createElement("div"),caption=document.createElement("span"),value=document.createElement("strong");caption.textContent=label;value.textContent=fmt(job.totals[key]);cell.append(caption,value);stats.append(cell);}
  note.textContent="Подтверждено строк: "+fmt(job.offset)+" из "+fmt(job.lines.length)+". Повторы внутри пакета нормализуются сервером. Существующие политики не изменяются.";
 }
 function lock(yes){for(const el of [input,file,form.elements.limit,form.elements.reason,form.elements.reviewed])el.disabled=yes;}
 function buttons(){start.disabled=running||reading||!!(job&&job.offset<job.lines.length);pause.hidden=!running;pause.disabled=paused;resume.hidden=running||!job||job.offset>=job.lines.length;edit.hidden=resume.hidden;}
 file.addEventListener("change",async()=>{
  if(!file.files.length||running||reading)return;
  const f=file.files[0];if(f.size>MAX_BYTES){show("Файл больше 52 МиБ.");file.value="";return;}
  reading=true;buttons();
  try{input.value=await f.text();show("Файл загружен. Проверьте параметры и нажмите «Добавить сайты».");}
  catch{show("Не удалось прочитать файл.");}
  finally{reading=false;buttons();}
 });
 async function run(){
  if(running||!job)return;running=true;paused=false;buttons();
  try{
   while(job.offset<job.lines.length&&!paused){
    const end=Math.min(job.offset+BATCH,job.lines.length),lines=job.lines.slice(job.offset,end);
    show("Импорт: строки "+fmt(job.offset+1)+"–"+fmt(end)+" из "+fmt(job.lines.length));
    const body=new URLSearchParams(job.fields);body.set("origins",lines.join("\n"));
    const response=await fetch("/import",{method:"POST",credentials:"same-origin",headers:{"Accept":"application/json"},body,redirect:"error"});
    if(!response.ok)throw new Error("HTTP "+response.status);
    const got=await response.json();
    for(const key of Object.keys(labels)){if(!Number.isSafeInteger(got[key])||got[key]<0||got[key]>lines.length)throw new Error("некорректное подтверждение");}
    if(got.processed!==got.created+got.existing||got.processed<1||got.queued+got.deferred+got.blocked+got.other>got.created)throw new Error("несогласованная статистика");
    for(const key of Object.keys(labels))job.totals[key]+=got[key];
    job.offset=end;render();
    // Yield between requests; don't compete aggressively with crawl locks.
    if(!paused&&job.offset<job.lines.length)await new Promise(resolve=>setTimeout(resolve,150));
   }
   if(job.offset===job.lines.length){show("Импорт завершён. Обновите список источников при необходимости.");lock(false);}
   else show("Импорт приостановлен после подтверждённого пакета.");
  }catch(err){show("Пакет начиная со строки "+fmt(job.offset+1)+" не подтверждён ("+err.message+"). Можно продолжить; повтор не создаёт дубликаты. При потере ответа ранее добавленные сайты будут посчитаны как существующие.");}
  finally{running=false;buttons();}
 }
 form.addEventListener("submit",e=>{
  e.preventDefault();if(running||reading||job&&job.offset<job.lines.length)return;
  const raw=input.value;if(new Blob([raw]).size>MAX_BYTES){show("Список больше 52 МиБ.");return;}
  const rows=raw.split(/\r?\n/).map(v=>v.trim()).filter(Boolean);
  if(!rows.length||rows.length>MAX){show("Допустимо от 1 до 100 000 непустых строк.");return;}
  if(rows.some(v=>new Blob([v]).size>512)){show("Один из адресов превышает 512 байт. Исправьте список.");return;}
  const lines=[...new Set(rows)],fields={csrf:form.elements.csrf.value,limit:form.elements.limit.value,reason:form.elements.reason.value};
  if(form.elements.reviewed.checked)fields.reviewed="yes";
  job={lines,fields,offset:0,totals:Object.fromEntries(Object.keys(labels).map(k=>[k,0]))};lock(true);render();run();
 });
 pause.addEventListener("click",()=>{paused=true;pause.disabled=true;show("Пауза после текущего пакета…");});
 resume.addEventListener("click",run);
 edit.addEventListener("click",()=>{
  if(running||!job||job.offset>=job.lines.length)return;
  const done=job.offset,remaining=job.lines.slice(done);
  input.value=remaining.join("\n");file.value="";
  job=null;lock(false);buttons();
  show("Подтверждённые пакеты сохранены. Исправьте оставшиеся "+fmt(remaining.length)+" адресов и запустите новый импорт.");
  note.textContent="Предыдущий запуск: подтверждено "+fmt(done)+" строк. При новом запуске счётчики начнутся с нуля.";
  input.focus();
 });
 // Do not silently lose the unsent part when leaving the page.
 window.addEventListener("beforeunload",e=>{if(job&&job.offset<job.lines.length){e.preventDefault();e.returnValue="";}});
 buttons();
})();

;(()=>{
 const form=document.getElementById("rating-import-form");if(!form)return;
 const file=document.getElementById("rating-file"),start=document.getElementById("rating-start"),pause=document.getElementById("rating-pause"),progress=document.getElementById("rating-progress"),state=document.getElementById("rating-state");
 let busy=false,stop=false;const say=s=>state.textContent=s,fmt=n=>n.toLocaleString("ru-RU");
 // Store only acknowledged line offset and counts; the original file stays on the user's PC.
 const key="aionet-rating-import-v1";
 async function fingerprint(f){const first=await f.slice(0,65536).arrayBuffer(),last=await f.slice(Math.max(0,f.size-65536)).arrayBuffer();const b=new Uint8Array(first.byteLength+last.byteLength);b.set(new Uint8Array(first));b.set(new Uint8Array(last),first.byteLength);const hash=await crypto.subtle.digest("SHA-256",b);return f.name+":"+f.size+":"+f.lastModified+":"+Array.from(new Uint8Array(hash),x=>x.toString(16).padStart(2,"0")).join("")}
 pause.addEventListener("click",()=>{stop=true;say("Пауза после текущего пакета…")});
 form.addEventListener("submit",async e=>{
  e.preventDefault();if(busy||!file.files.length)return;const f=file.files[0];if(f.size>256*1024*1024){say("Файл больше 256 МиБ.");return}
  busy=true;stop=false;file.disabled=start.disabled=true;
  try{
   const id=await fingerprint(f);let saved;try{saved=JSON.parse(localStorage.getItem(key)||"null")}catch{}
   let job=saved&&saved.id===id?saved:{id,offset:0,created:0,existing:0,skipped:0};progress.max=f.size||1;progress.value=job.offset;
   const persist=()=>{localStorage.setItem(key,JSON.stringify(job));progress.value=job.offset;say("Обработано "+fmt(job.offset)+" / "+fmt(f.size)+" байт · новых "+fmt(job.created)+" · известных "+fmt(job.existing)+" · пропущено "+fmt(job.skipped))};
   while(job.offset<f.size&&!stop){
    // Consume complete lines only. Byte checkpoints survive browser restarts.
    const chunk=new Uint8Array(await f.slice(job.offset,Math.min(f.size,job.offset+256*1024)).arrayBuffer());let end=chunk.length;
    if(job.offset+end<f.size){end=chunk.lastIndexOf(10)+1;if(end===0)throw Error("Строка слишком длинная")}
    const text=new TextDecoder("utf-8",{fatal:true}).decode(chunk.slice(0,end)),lines=text.split(/\r?\n/).map(x=>x.trim()).filter(Boolean);
    // Exported extension files contain normalized domains only. Invalid lines must be corrected rather than silently accepted.
    if(lines.length>2000){let count=0;for(let i=0;i<end;i++)if(chunk[i]===10&&++count===2000){end=i+1;break}}
    const hosts=new TextDecoder("utf-8",{fatal:true}).decode(chunk.slice(0,end)).split(/\r?\n/).map(x=>x.trim()).filter(Boolean);
    if(hosts.length){const body=new URLSearchParams({csrf:form.elements.csrf.value,origins:hosts.join("\n")});let response;for(let attempt=0;attempt<3;attempt++){try{response=await fetch("/candidate-import",{method:"POST",credentials:"same-origin",body,headers:{Accept:"application/json"},signal:AbortSignal.timeout(50000)});if(response.ok||![409,429,503].includes(response.status))break}catch(err){if(attempt===2)throw err}if(stop)break;await new Promise(r=>setTimeout(r,2000*(attempt+1)))}if(!response?.ok)throw Error("HTTP "+(response?.status||"сеть"));const v=await response.json();for(const k of ["created","existing","skipped"]){if(!Number.isSafeInteger(v[k])||v[k]<0||v[k]>hosts.length)throw Error("Неверное подтверждение");job[k]+=v[k]}}
    job.offset+=end;persist();if(!stop)await new Promise(r=>setTimeout(r,120));
   }
   say((stop?"Пауза. Выберите тот же файл и продолжите.":"Импорт завершён.")+" Новых: "+fmt(job.created)+"; известных: "+fmt(job.existing)+"; пропущено: "+fmt(job.skipped));
  }catch(err){say("Импорт остановлен: "+err.message+". Подтверждённый прогресс сохранён. Повторите с тем же файлом.")}
  finally{busy=false;file.disabled=start.disabled=false}
 });
})();

;(()=>{
 const f=document.getElementById("maps-file-form");if(!f)return;
 const file=document.getElementById("maps-file"),progress=document.getElementById("maps-progress"),status=document.getElementById("maps-import-status");
 let running=false,paused=false;
 document.getElementById("maps-stop").onclick=()=>{paused=true;status.textContent="Пауза после пакета"};
 f.addEventListener("submit",async e=>{
  e.preventDefault();if(running||!file.files.length)return;
  const input=file.files[0];if(input.size>64*1024*1024){status.textContent="Разделите файл на части до 64 МиБ.";return}
  running=true;paused=false;
  const buttons=[...f.querySelectorAll("button[type=submit],button:not([type])")];for(const b of buttons)b.disabled=true;
  try{
   const buf=await input.arrayBuffer(),hash=Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",buf)),x=>x.toString(16).padStart(2,"0")).join("");
   const rows=JSON.parse(new TextDecoder("utf-8",{fatal:true}).decode(buf));if(!Array.isArray(rows)||rows.length===0)throw Error("Нужен непустой JSON-массив");
   const params={id:f.elements.id.value,city:f.elements.city.value,category:f.elements.category.value};const key="aionet-map-file:"+hash+":"+params.id+":"+params.city+":"+params.category;
   let saved;try{saved=JSON.parse(localStorage.getItem(key)||"null")}catch{}
   let j=saved&&saved.offset>=0&&saved.offset<=rows.length?saved:{offset:0,imported:0,discovered:0};progress.max=rows.length;progress.value=j.offset;
   while(j.offset<rows.length&&!paused){
    let n=Math.min(50,rows.length-j.offset),body;
    while(n){body=new URLSearchParams({csrf:f.elements.csrf.value,action:"import",...params,rows:JSON.stringify(rows.slice(j.offset,j.offset+n))});if(new TextEncoder().encode(body.toString()).length<=600000)break;n=Math.floor(n/2)}
    if(!n)throw Error("Слишком большая запись");
    const r=await fetch("/maps-admin",{method:"POST",body,credentials:"same-origin",signal:AbortSignal.timeout(55000)});if(!r.ok)throw Error("HTTP "+r.status);
    const v=await r.json();if(v.scanned!==n||!Number.isInteger(v.imported)||v.imported<0||v.imported>n||!Number.isInteger(v.discovered)||v.discovered<0||v.discovered>v.imported)throw Error("Некорректное подтверждение");
    j.offset+=n;j.imported+=v.imported;j.discovered+=v.discovered;localStorage.setItem(key,JSON.stringify(j));progress.value=j.offset;status.textContent="Обработано "+j.offset+" / "+rows.length+" · импортировано "+j.imported+" · новых доменов "+j.discovered;
   }
   status.textContent+=(paused?" · Пауза: выберите тот же файл для продолжения":" · Завершено");
  }catch(err){status.textContent="Остановлено: "+err.message+". Повторите с тем же файлом."}
  finally{running=false;for(const b of buttons)b.disabled=false}
 });
})();
