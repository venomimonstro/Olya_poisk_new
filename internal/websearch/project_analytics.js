/* Only the reviewed provider library, never execute administrator supplied code.
   Consent is per page: no persistent identifier before opting in. */
(function () {
  "use strict";
  var self = document.currentScript;
  var id = self && self.dataset.counter;
  if (!id || !/^[1-9][0-9]{0,11}$/.test(id) || location.pathname !== "/" || location.search || location.hash) return;
  function init() {
    var accept = document.getElementById("project-analytics-accept");
    var decline = document.getElementById("project-analytics-decline");
    var notice = document.getElementById("project-analytics-consent");
    if (!accept || !decline || !notice) return;
    decline.addEventListener("click", function () { notice.hidden = true; });
    accept.addEventListener("click", function () {
      notice.hidden = true;
      if (window.ym) return;
      window.ym = function () { (window.ym.a = window.ym.a || []).push(arguments); };
      window.ym.l = Date.now();
      window.ym(Number(id), "init", {webvisor:false, clickmap:false, trackLinks:false, accurateTrackBounce:false, sendTitle:false, defer:true});
      window.ym(Number(id), "hit", location.origin + "/", {referer:"", title:"AIONET"});
      var script = document.createElement("script");
      script.async = true;
      script.src = "https://mc.yandex.ru/metrika/tag.js";
      script.referrerPolicy = "no-referrer";
      document.head.appendChild(script);
    }, {once:true});
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init, {once:true}); else init();
}());
