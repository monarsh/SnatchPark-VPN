import API from "../api.js";
import UI from "../ui.js";
import { pollEvery } from "../main.js";
import { pathSummary } from "./dashboard.js";

let filter = "";

async function loadTable(el) {
  const [peers, sites] = await Promise.all([API.peers(), API.sites()]);
  const body = el.querySelector("#peer-body");
  if (!body) return;
  const q = filter.toLowerCase();
  const shown = peers.filter((p) => !q || [p.name, p.hostname, p.overlay_ip, p.os, (p.tags || []).join(" "), p.site_name]
    .some((v) => String(v || "").toLowerCase().includes(q)));

  body.innerHTML = shown.map((p) => `
    <tr class="${p.approved ? "" : "muted-row"}">
      <td class="mono">${UI.escapeHtml(p.name)}<div class="subtext">${UI.escapeHtml(p.hostname || "")}</div></td>
      <td class="mono">${UI.escapeHtml(p.overlay_ip)}</td>
      <td>${UI.escapeHtml(p.os || "N/A")}<div class="subtext">${UI.escapeHtml(p.client_version || "")}</div></td>
      <td><div class="chips">${(p.tags || []).map((t) => `<span class="chip violet">${UI.escapeHtml(t)}</span>`).join("") || "—"}</div></td>
      <td>${p.site_name ? `<span class="chip ok">${UI.escapeHtml(p.site_name)}</span>` : "—"}</td>
      <td>${p.approved ? UI.statusChip(p.online ? "online" : "offline") : UI.statusChip("waiting")}</td>
      <td>${pathSummary(p, peers)}</td>
      <td class="mono subtext">${(p.endpoints || []).map(UI.escapeHtml).join("<br>") || "—"}${p.relay_addr ? `<br>relay ${UI.escapeHtml(p.relay_addr)}` : ""}</td>
      <td class="time">${UI.fmtTime(p.last_seen)}</td>
      <td><div class="toolbar-tools">
        ${p.approved ? "" : `<button class="btn btn-sm btn-primary" data-approve="${p.id}">Approve</button>`}
        <button class="btn btn-sm icon-only" data-edit="${p.id}" title="Edit">✎</button>
        <button class="btn btn-sm btn-danger icon-only" data-del="${p.id}" title="Delete">🗑</button>
      </div></td>
    </tr>`).join("") || UI.emptyRow(10, peers.length ? "No peer matches the filter." : "No peers yet. Create an auth key and enroll a peer.");

  const find = (id) => peers.find((p) => p.id === Number(id));
  el.querySelectorAll("[data-approve]").forEach((b) => {
    b.onclick = async () => {
      try {
        await API.updatePeer(b.dataset.approve, { approved: true });
        UI.toast("Peer approved.", "ok");
        await loadTable(el);
      } catch (e) { UI.toast(e.message, "err"); }
    };
  });
  el.querySelectorAll("[data-edit]").forEach((b) => { b.onclick = () => editModal(el, find(b.dataset.edit), sites); });
  el.querySelectorAll("[data-del]").forEach((b) => {
    b.onclick = async () => {
      const p = find(b.dataset.del);
      const ok = await UI.confirmDialog("Delete peer", `Delete peer "${p.name}"? It must enroll again with a new auth key.`, "Delete", true);
      if (!ok) return;
      try {
        await API.deletePeer(p.id);
        UI.toast("Peer deleted.", "ok");
        await loadTable(el);
      } catch (e) { UI.toast(e.message, "err"); }
    };
  });
}

function editModal(el, p, sites) {
  if (!p) return;
  const siteOpts = [`<option value="0">No (normal peer)</option>`]
    .concat(sites.map((s) => `<option value="${s.id}" ${s.id === p.site_id ? "selected" : ""}>${UI.escapeHtml(s.name)}</option>`)).join("");
  const { close } = UI.modal(`Edit peer "${p.name}"`, `
    ${UI.formField("Name", "p-name", `<input type="text" id="p-name" value="${UI.escapeHtml(p.name)}">`)}
    ${UI.formField("Tags (comma separated)", "p-tags", `<input type="text" id="p-tags" value="${UI.escapeHtml((p.tags || []).join(", "))}" placeholder="for example field, car">`)}
    ${UI.formField("Site router of", "p-site", `<select id="p-site">${siteOpts}</select>`)}
    <p class="subtext">A site router forwards traffic to the local subnets of its site. Choose the router for each subnet on the Sites &amp; Subnets page.</p>
    <div class="form-row">
      <label><input type="checkbox" id="p-approved" ${p.approved ? "checked" : ""} style="width:auto; margin-right:6px;">Approved (can join the network)</label>
    </div>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="p-save">Save</button>
    </div>`);
  document.getElementById("p-save").onclick = async () => {
    try {
      await API.updatePeer(p.id, {
        name: document.getElementById("p-name").value.trim(),
        tags: document.getElementById("p-tags").value.split(",").map((t) => t.trim()).filter(Boolean),
        site_id: Number(document.getElementById("p-site").value),
        approved: document.getElementById("p-approved").checked,
      });
      close();
      UI.toast("Peer updated.", "ok");
      await loadTable(el);
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

async function render(el) {
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Peers</h1>
        <p class="sub">Devices in the network: approve, tag, delete, and choose site routers</p>
      </div>
      <div class="actions"><a class="btn btn-primary" href="#/authkeys">＋ Enroll a peer</a></div>
    </div>
    <div class="filter-bar">
      <input type="search" id="peer-q" placeholder="Filter by name, IP, OS, tag or site" value="${UI.escapeHtml(filter)}">
    </div>
    <div class="card">
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>Name</th><th>Overlay IP</th><th>OS</th><th>Tags</th><th>Site router</th><th>Status</th><th>Paths</th><th>Endpoints</th><th>Last seen</th><th></th></tr>
          </thead>
          <tbody id="peer-body"></tbody>
        </table>
      </div>
    </div>`;
  el.querySelector("#peer-q").oninput = (e) => { filter = e.target.value; loadTable(el).catch(() => {}); };
  await loadTable(el);
  const tick = async () => {
    if (!el.isConnected) return;
    // Do not repaint while a dialog is open.
    if (document.getElementById("modal").hidden) await loadTable(el);
    pollEvery(5000, tick);
  };
  pollEvery(5000, tick);
}

export default { mount(el) { return render(el); } };
