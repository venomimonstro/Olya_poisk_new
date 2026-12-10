(() => {
 const table=document.getElementById("sources-table");if(!table)return;
 const rows=Array.from(table.querySelectorAll("tr[data-origin]"));
 const search=document.getElementById("source-filter"),status=document.getElementById("status-filter"),all=document.getElementById("select-visible"),count=document.getElementById("selection-count");
 const checkbox=row=>row.querySelector('input[name="selected"]');
 function update(){const visible=rows.filter(r=>!r.hidden),selected=rows.filter(r=>checkbox(r).checked);count.textContent="Выбрано: "+selected.length+" · показано: "+visible.length;all.checked=visible.length>0&&visible.every(r=>checkbox(r).checked);all.indeterminate=!all.checked&&visible.some(r=>checkbox(r).checked);}
 function filter(){const q=search.value.trim().toLowerCase();for(const row of rows){row.hidden=!(row.dataset.origin.toLowerCase().includes(q)&&(!status.value||row.dataset.approved===status.value));if(row.hidden)checkbox(row).checked=false;}update();}
 search.addEventListener("input",filter);status.addEventListener("change",filter);
 all.addEventListener("change",()=>{for(const r of rows){if(!r.hidden)checkbox(r).checked=all.checked;}update();});
 table.addEventListener("change",update);update();
})();