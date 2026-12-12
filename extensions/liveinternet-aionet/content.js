(()=>{
 if(window.top!==window||document.getElementById("aionet-rating-panel"))return;
 const panel=document.createElement("aside");panel.id="aionet-rating-panel";
 Object.assign(panel.style,{position:"fixed",right:"12px",bottom:"12px",zIndex:"2147483647",background:"#fff",color:"#17243a",border:"1px solid #cbd5e1",borderRadius:"12px",boxShadow:"0 3px 20px #0003",padding:"12px",font:"13px system-ui",maxWidth:"310px"});
 const title=document.createElement("strong");title.textContent="AIONET · сбор рейтинга";panel.append(title);
 const status=document.createElement("div");status.textContent="Готов к сбору";status.style.margin="8px 0";panel.append(status);
 const capture=document.createElement("button"),next=document.createElement("button"),auto=document.createElement("button"),stop=document.createElement("button");
 capture.textContent="Сохранить страницу";next.textContent="Сохранить и далее";auto.textContent="Автосбор";stop.textContent="Стоп";for(const b of [capture,next,auto,stop]){b.type="button";b.style.margin="3px";panel.append(b)}
 document.documentElement.append(panel);
 let busy=false,last="",timer,navTimer,watchdog,automatic=false;
 const fmt=n=>Number(n).toLocaleString("ru-RU");
 function say(s){status.textContent=s}
 async function save(goNext=false){
  if(busy)return;busy=true;capture.disabled=next.disabled=true;
  try{
   const hosts=AionetRating.extract(document,location.href);
   if(!hosts.length){say("Нет ссылок статистики. Проверьте загрузку рейтинга; при ограничении не повторяйте запрос автоматически.");return}
   const r=await chrome.runtime.sendMessage({kind:"capture",hosts});
   if(!r?.ok)throw Error(r?.error||"Ошибка хранения");
   last=location.href+"\n"+hosts.join(",");
   say("На странице "+fmt(hosts.length)+" · новых "+fmt(r.added)+" · всего "+fmt(r.count));
   if(automatic&&!goNext){clearTimeout(watchdog);if(r.count>=1000000){await stopAuto("Достигнут лимит 1 000 000");return}const url=AionetRating.nextLink(document,location.href);if(!url){await stopAuto("Следующая страница отсутствует");return}const a=await chrome.runtime.sendMessage({kind:"autoAdvance",next:url,signature:hosts.join(",")});if(!a?.ok||!a.active){await stopAuto(a?.reason||a?.error||"Автосбор остановлен");return}say(status.textContent+" · переход через "+a.delay+" с");navTimer=setTimeout(()=>{if(automatic)location.assign(a.next)},a.delay*1000);return}
   if(goNext){if(r.count>=1000000){say("Достигнут лимит 1 000 000. Экспортируйте базу.");return}
    const url=AionetRating.nextLink(document,location.href);if(!url){say(status.textContent+" · следующая ссылка отсутствует");return}
    // Explicit single navigation, no background requests or restriction bypass.
    location.assign(url);
   }
  }catch(e){if(automatic)await stopAuto("Не сохранено: "+e.message);else say("Не сохранено: "+e.message+"; повторите после устранения ошибки.")}
  finally{busy=false;capture.disabled=next.disabled=false}
 }
 async function stopAuto(reason){automatic=false;clearTimeout(navTimer);clearTimeout(watchdog);try{await chrome.runtime.sendMessage({kind:"autoStop"})}catch{}say(reason||"Автосбор остановлен. Данные сохранены.")}
 async function arm(){
  automatic=true;last="";clearTimeout(watchdog);
  watchdog=setTimeout(()=>{if(automatic&&!navTimer)stopAuto("Рейтинг не загрузился или ограничил доступ. Данные сохранены.")},30000);
  observe();
 }
 capture.onclick=()=>{if(!automatic)save()};next.onclick=()=>{if(!automatic)save(true)};
 stop.onclick=()=>stopAuto();
 auto.onclick=async()=>{if(automatic||busy)return;if(!confirm("Запустить последовательный сбор разрешённых страниц? Автосбор соблюдает robots.txt, задержку и останавливается при ограничении. Используйте только если правила источника разрешают автоматизацию."))return;try{const r=await chrome.runtime.sendMessage({kind:"autoStart"});if(!r?.ok||!r.active)throw Error(r?.error||"Автосбор недоступен");await arm()}catch(e){say(e.message)}};
 chrome.runtime.sendMessage({kind:"autoStatus"}).then(r=>{if(r?.ok&&r.active)arm()}).catch(()=>{});
 // On pages opened by the operator, capture rendered entries automatically.
 // Mutation debounce handles JS-rendered ratings without polling network.
 function observe(){clearTimeout(timer);timer=setTimeout(()=>{if(automatic&&navTimer)return;const hosts=AionetRating.extract(document,location.href);if(hosts.length&&last!==location.href+"\n"+hosts.join(","))save()},800)}
 const observer=new MutationObserver(records=>{if(records.some(r=>!panel.contains(r.target)))observe()});
 observer.observe(document.documentElement,{childList:true,subtree:true,attributes:true,attributeFilter:["href","data-href","data-url"]});window.addEventListener("hashchange",observe);observe();
})();
