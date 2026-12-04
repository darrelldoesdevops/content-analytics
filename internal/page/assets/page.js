"use strict";
(function () {
  const drawer = () => document.getElementById("drawer");

  function close() {
    const d = drawer();
    if (d) d.classList.remove("open");
  }

  async function open(href) {
    const r = await fetch(href.replace(/\/$/, "") + "/drawer");
    if (!r.ok) throw new Error(String(r.status));
    const d = drawer();
    d.innerHTML = await r.text();
    d.classList.add("open");
    d.focus();
  }

  document.addEventListener("click", (e) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
    const shut = e.target.closest("[data-close]");
    if (shut && shut.closest("#drawer")) {
      e.preventDefault();
      close();
      return;
    }
    const a = e.target.closest("a[data-drawer]");
    if (!a) return;
    e.preventDefault();
    const href = a.getAttribute("href");
    open(href).catch(() => { location.href = href; });
  });

  const draftKey = (form) => "call " + form.getAttribute("action");

  function restore() {
    const form = document.querySelector("form[data-call]");
    if (!form) return;
    const draft = sessionStorage.getItem(draftKey(form));
    if (!draft) return;
    sessionStorage.removeItem(draftKey(form));
    for (const [name, value] of Object.entries(JSON.parse(draft))) {
      const field = form.elements[name];
      if (field && !/_digest$/.test(name)) field.value = value;
    }
  }
  document.addEventListener("DOMContentLoaded", restore);

  document.addEventListener("submit", async (e) => {
    const form = e.target.closest("form[data-call]");
    if (!form) return;
    e.preventDefault();
    const said = form.querySelector("[data-said]");
    const button = form.querySelector("button[type=submit]");
    const call = Object.fromEntries(new FormData(form));
    button.disabled = true;
    said.textContent = "Saving…";
    try {
      const r = await fetch(form.getAttribute("action"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(call),
      });
      const body = await r.json().catch(() => ({}));
      if (r.status === 201) {
        said.textContent = "Saved.";
        location.reload();
        return;
      }
      if (r.status === 409 && /changed/.test(body.error || "")) {
        sessionStorage.setItem(draftKey(form), JSON.stringify(call));
        const again = /step 1/.test(body.error) ? form.dataset.step1 : location.pathname + location.search;
        said.textContent = "Not saved: the numbers changed since you opened this page. Your words are kept. ";
        const a = document.createElement("a");
        a.href = again;
        a.textContent = /step 1/.test(body.error) ? "Open step 1 again" : "Reload";
        said.append(a);
        return;
      }
      said.textContent = "Not saved: " + (body.error || r.status);
    } catch (err) {
      said.textContent = "Not saved: " + err.message;
    }
    button.disabled = false;
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") close();
  });
})();
