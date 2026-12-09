(() => {
  const form = document.querySelector(".composer");
  if (!form) return;
  const button = form.querySelector('button[type="submit"]');
  const input = form.querySelector("textarea");
  const status = form.querySelector(".loading-status");
  let submitting = false;
  const disabledByServer = button.disabled;
  function reset() {
    submitting = false;
    button.disabled = disabledByServer;
    button.textContent = "Отправить ↑";
    status.hidden = true;
  }
  form.addEventListener("submit", event => {
    if (submitting || disabledByServer) { event.preventDefault(); return; }
    submitting = true;
    button.disabled = true;
    button.textContent = "Ответ готовится";
    status.hidden = false;
  });
  input.addEventListener("keydown", event => {
    if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && !button.disabled) {
      event.preventDefault();
      form.requestSubmit();
    }
  });
  window.addEventListener("pageshow", reset);
  if (document.querySelector(".thread .message")) form.scrollIntoView({block:"end"});
})();