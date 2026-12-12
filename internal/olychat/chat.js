(() => {
  // All generated text remains escaped plain text, never HTML.
  const form = document.querySelector(".composer");
  if (form) {
    const button = form.querySelector('button[type="submit"]');
    const input = form.querySelector("textarea");
    const status = form.querySelector(".loading-status");
    const count = document.getElementById("question-count");
    const thread = document.querySelector(".thread");
    const history = document.querySelector(".dialog-list");
    const disabledByServer = button.disabled;
    let submitting = false;
    const update = () => { if (count) count.textContent = Array.from(input.value).length + " / 4000"; };
    function reset() {
      submitting = false; button.disabled = disabledByServer;
      button.textContent = "Отправить ↑"; status.hidden = true; update();
    }
    form.addEventListener("submit", event => {
      if (submitting || disabledByServer) { event.preventDefault(); return; }
      submitting = true; button.disabled = true;
      button.textContent = "Ответ готовится"; status.hidden = false;
    });
    input.addEventListener("input", update);
    input.addEventListener("keydown", event => {
      if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && !event.isComposing && !button.disabled) {
        event.preventDefault(); form.requestSubmit();
      }
    });
    document.querySelectorAll(".starter").forEach(el => el.addEventListener("click", () => {
      input.value = el.dataset.question || ""; update(); input.focus();
    }));
    document.querySelectorAll(".copy-message").forEach(el => el.addEventListener("click", async () => {
      const value = el.closest(".message").querySelector(".text").textContent;
      try { await navigator.clipboard.writeText(value); el.textContent = "Скопировано"; }
      catch (_) { el.textContent = "Не удалось скопировать"; }
    }));
    document.querySelectorAll('button[value="delete"]').forEach(el => el.addEventListener("click", e => {
      if (!window.confirm("Удалить этот диалог?")) e.preventDefault();
    }));
    window.addEventListener("pageshow", reset);
    if (history && matchMedia("(max-width:720px)").matches) history.open = false;
    if (thread && thread.querySelector(".message")) thread.scrollTop = thread.scrollHeight;
    update();
  }
  const prompt = document.getElementById("system-prompt");
  const promptCount = document.getElementById("prompt-count");
  if (prompt && promptCount) {
    const updatePrompt = () => { const n = new TextEncoder().encode(prompt.value).length; promptCount.textContent = n + " / 6000 байт UTF-8"; prompt.setCustomValidity(n > 6000 ? "Сократите правила до 6000 байт." : ""); };
    prompt.addEventListener("input", updatePrompt); updatePrompt();
  }
  const filter = document.getElementById("model-filter");
  if (filter) {
    const rows = Array.from(document.querySelectorAll("tr[data-model]"));
    const count = document.getElementById("model-count");
    const picked = document.getElementById("model-picked");
    const search = () => {
      const q = filter.value.trim().toLowerCase(); let n = 0;
      rows.forEach(row => { row.hidden = !row.textContent.toLowerCase().includes(q); if (!row.hidden) n++; });
      count.textContent = "Показано " + n + " из " + rows.length;
    };
    filter.addEventListener("input", search); search();
    document.querySelectorAll(".pick-model").forEach(el => el.addEventListener("click", () => {
      const select = document.getElementById("model-" + el.dataset.tier);
      const id = el.closest("tr").dataset.model;
      if (select && Array.from(select.options).some(o => o.value === id)) {
        select.value = id;
        picked.textContent = el.dataset.tier.toUpperCase() + ": " + id + ". Нажмите «Сохранить настройки» для применения.";
      }
    }));
  }
})();
