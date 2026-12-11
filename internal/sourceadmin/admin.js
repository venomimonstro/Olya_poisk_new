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
