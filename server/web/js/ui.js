const UI = (() => {

  const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

  function toast(msg, type = "info", ms = 3500) {
    const box = document.getElementById("toasts");
    const el = document.createElement("div");
    el.className = `toast ${type}`;
    const icon = { ok: "✓", err: "✕", warn: "!", info: "i" }[type] || "i";
    el.innerHTML = `<span>${icon}</span><span>${escapeHtml(msg)}</span>`;
    box.appendChild(el);
    setTimeout(() => { el.classList.add("out"); setTimeout(() => el.remove(), 280); }, ms);
    return el;
  }

  function escapeHtml(s) {
    return String(s ?? "").replace(/[&<>"']/g, (c) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
    })[c]);
  }

  function fmtTime(iso) {
    if (!iso) return "N/A";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return String(iso);
    const p = (n) => String(n).padStart(2, "0");
    return `${pad(d.getDate())}-${MONTHS[d.getMonth()]}-${d.getFullYear()} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
  }

  function pad(n) { return String(n).padStart(2, "0"); }

  function fmtSize(bytes) {
    if (bytes == null) return "—";
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1048576) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / 1048576).toFixed(2)} MB`;
  }

  function fmtDuration(ms) {
    if (ms == null) return "—";
    const s = Math.round(ms / 1000);
    if (s < 60) return `${s}s`;
    const m = Math.floor(s / 60);
    if (m < 60) return `${m}m ${s % 60}s`;
    return `${Math.floor(m / 60)}h ${m % 60}m`;
  }

  function statusChip(status) {
    const map = {
      pending: ["dim", "Pending"],
      transferring: ["info", "Transferring"],
      success: ["ok", "Success"],
      failed: ["err", "Failed"],
      cancelled: ["dim", "Cancelled"],
      online: ["ok", "Online"],
      direct: ["ok", "Direct"],
      relay: ["warn", "Relay"],
      none: ["dim", "No path"],
      approved: ["ok", "Approved"],
      waiting: ["warn", "Waiting approval"],
      revoked: ["err", "Revoked"],
      expired: ["dim", "Expired"],
      used: ["dim", "Used"],
      active: ["ok", "Active"],
      offline: ["dim", "Offline"],
      bootloader: ["ok", "In bootloader"],
      notbootloader: ["dim", "Not in bootloader"],
    };
    const [cls, label] = map[status] || ["dim", status || "—"];
    return `<span class="chip ${cls}">${escapeHtml(label)}</span>`;
  }

  function roleChip(role) {
    const map = { admin: ["warn", "admin"], operator: ["info", "operator"] };
    const [cls, label] = map[role] || ["dim", role || "—"];
    return `<span class="chip ${cls}">${escapeHtml(label)}</span>`;
  }

  let modalId = 0;

  function modal(title, bodyHtml, opts = {}) {
    const backdrop = document.getElementById("modal-backdrop");
    const modalEl = document.getElementById("modal");
    backdrop.hidden = false;
    modalEl.hidden = false;
    // Optional size variant; every open resets it so a wide modal never leaks
    // into the next (default-width) dialog.
    modalEl.classList.toggle("wide", !!opts.wide);
    modalEl.innerHTML = `<h3>${escapeHtml(title)}</h3>${bodyHtml}`;
    modalId++;
    const current = modalId;
    const close = () => {
      if (modalId === current) { backdrop.hidden = true; modalEl.hidden = true; modalEl.innerHTML = ""; }
    };
    backdrop.onclick = close;
    const btns = modalEl.querySelectorAll("[data-close]");
    btns.forEach((b) => (b.onclick = close));
    return { el: modalEl, close };
  }

  function confirmDialog(title, msg, okLabel = "Confirm", danger = false) {
    return new Promise((resolve) => {
      const { close } = modal(title, `
        <p>${escapeHtml(msg)}</p>
        <div class="form-actions">
          <button class="btn btn-ghost" data-close>Cancel</button>
          <button class="btn ${danger ? "btn-danger" : "btn-primary"}" id="confirm-yes">${escapeHtml(okLabel)}</button>
        </div>`);
      document.getElementById("confirm-yes").onclick = () => { close(); resolve(true); };
    });
  }

  function formField(label, id, inputHtml) {
    return `<div class="form-row"><label for="${id}">${escapeHtml(label)}</label>${inputHtml}</div>`;
  }

  function emptyRow(colspan, msg) {
    return `<tr><td colspan="${colspan}" class="table-empty">${escapeHtml(msg)}</td></tr>`;
  }

  // Human label for a rule selector such as "site:3", using lookup tables.
  function selectorLabel(sel, names = {}) {
    if (sel === "*") return `<span class="chip violet">everyone</span>`;
    const [kind, val] = String(sel).split(":");
    const cls = { peer: "info", group: "warn", site: "ok", subnet: "ok", tag: "violet" }[kind] || "dim";
    const name = (names[kind] && names[kind][val]) || val;
    return `<span class="chip ${cls}">${escapeHtml(kind)}: ${escapeHtml(name)}</span>`;
  }

  // The Clipboard API works only on HTTPS and localhost. On plain HTTP (for
  // example http://SERVER:8080) copy through a hidden text area instead.
  async function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      try {
        await navigator.clipboard.writeText(text);
        toast("Copied.", "ok");
        return;
      } catch (_) { /* fall back below */ }
    }
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.cssText = "position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;";
    // Inside an open modal, so that the focus stays in the dialog.
    const modalEl = document.getElementById("modal");
    (modalEl && !modalEl.hidden ? modalEl : document.body).appendChild(ta);
    ta.focus();
    ta.select();
    ta.setSelectionRange(0, text.length);
    let ok = false;
    try { ok = document.execCommand("copy"); } catch (_) { ok = false; }
    ta.remove();
    if (ok) toast("Copied.", "ok");
    else toast("Copy failed: select the text and copy it by hand.", "warn");
  }

  return { toast, escapeHtml, fmtTime, fmtSize, fmtDuration, statusChip, roleChip, modal, confirmDialog, formField, emptyRow, selectorLabel, copyText };
})();

export default UI;