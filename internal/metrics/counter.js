/* AIONET Metrics: explicit page keys only, no cookies or browser storage. */
(function () {
  "use strict";
  const script = document.currentScript;
  if (!script || window.OLYMetrics || !window.crypto || !window.crypto.getRandomValues) return;
  const counter = script.dataset.counter || "";
  const endpoint = script.dataset.endpoint || "";
  if (!/^[a-f0-9]{32}$/.test(counter)) return;
  let target;
  try { target = new URL(endpoint); } catch (_) { return; }
  if (target.protocol !== "https:" || target.username || target.password ||
      target.pathname !== "/v1/events" || target.search || target.hash) return;
  const keyPattern = /^[a-z][a-z0-9_-]{0,47}$/;
  let active = 0;
  async function send(kind, key) {
    if (typeof key !== "string" || !keyPattern.test(key) || active >= 4) return false;
    active++;
    try {
      const bytes = new Uint8Array(16);
      window.crypto.getRandomValues(bytes);
      const id = Array.from(bytes, b => b.toString(16).padStart(2, "0")).join("");
      const response = await fetch(target.href, {
        method: "POST",
        mode: "cors",
        credentials: "omit",
        redirect: "error",
        referrerPolicy: "no-referrer",
        cache: "no-store",
        keepalive: true,
        headers: {"Content-Type": "text/plain;charset=UTF-8"},
        body: JSON.stringify({counter, id, kind, key})
      });
      return response.status === 204;
    } catch (_) { return false; }
    finally { active--; }
  }
  window.OLYMetrics = Object.freeze({
    pageview: key => send("pageview", key),
    goal: key => send("goal", key)
  });
  // The site owner controls consent and invokes these methods explicitly.
}());
