import API from "../api.js";
import UI from "../ui.js";
import Session from "../session.js";

async function load(el) {
  const [groups, peers] = await Promise.all([API.groups(), API.peers()]);
  const body = el.querySelector("#grp-body");
  if (!body) return;
  const names = Object.fromEntries(peers.map((p) => [p.id, p.name]));
  const admin = Session.isAdmin();
  body.innerHTML = groups.map((g) => `
    <tr>
      <td class="mono">${UI.escapeHtml(g.name)}</td>
      <td><div class="chips">${g.members.map((m) => `<span class="chip info">${UI.escapeHtml(names[m] || `#${m}`)}</span>`).join("") || "—"}</div></td>
      <td class="mono subtext">group:${g.id}</td>
      <td class="time">${UI.fmtTime(g.created_at)}</td>
      <td>${admin ? `<div class="toolbar-tools">
        <button class="btn btn-sm icon-only" data-edit="${g.id}" title="Edit">✎</button>
        <button class="btn btn-sm btn-danger icon-only" data-del="${g.id}" title="Delete">🗑</button></div>` : ""}</td>
    </tr>`).join("") || UI.emptyRow(5, "No groups.");

  const find = (id) => groups.find((g) => g.id === Number(id));
  el.querySelectorAll("[data-edit]").forEach((b) => { b.onclick = () => groupModal(el, find(b.dataset.edit), peers); });
  el.querySelectorAll("[data-del]").forEach((b) => {
    b.onclick = async () => {
      const g = find(b.dataset.del);
      if (!await UI.confirmDialog("Delete group", `Delete group "${g.name}"? Rules that name it lose it.`, "Delete", true)) return;
      try { await API.deleteGroup(g.id); UI.toast("Group deleted.", "ok"); await load(el); } catch (e) { UI.toast(e.message, "err"); }
    };
  });
  return peers;
}

function groupModal(el, g, peers) {
  const isNew = !g;
  g = g || { name: "", members: [] };
  const { close } = UI.modal(isNew ? "Add group" : `Edit group "${g.name}"`, `
    ${UI.formField("Name", "g-name", `<input type="text" id="g-name" value="${UI.escapeHtml(g.name)}" placeholder="admins">`)}
    <div class="form-row"><label>Members</label>
      <div class="pick-list">${peers.map((p) => `
        <label><input type="checkbox" value="${p.id}" ${g.members.includes(p.id) ? "checked" : ""}>
          <span class="mono">${UI.escapeHtml(p.name)}</span><span class="hint">${UI.escapeHtml(p.overlay_ip)}</span></label>`).join("")
        || `<div class="table-empty">No peers.</div>`}</div>
    </div>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="g-save">${isNew ? "Create group" : "Save"}</button>
    </div>`);
  document.getElementById("g-save").onclick = async () => {
    const body = {
      name: document.getElementById("g-name").value.trim(),
      members: [...document.querySelectorAll(".pick-list input:checked")].map((i) => Number(i.value)),
    };
    if (!body.name) return UI.toast("Name is required.", "warn");
    try {
      if (isNew) await API.createGroup(body); else await API.updateGroup(g.id, body);
      close();
      UI.toast(isNew ? "Group created." : "Group updated.", "ok");
      await load(el);
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

async function render(el) {
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Groups</h1>
        <p class="sub">Named sets of peers, for example admins. Use them in access rules.</p>
      </div>
      <div class="actions">${Session.isAdmin() ? `<button class="btn btn-primary" id="grp-add">＋ Add group</button>` : ""}</div>
    </div>
    <div class="card">
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Name</th><th>Members</th><th>Selector</th><th>Created</th><th></th></tr></thead>
          <tbody id="grp-body"></tbody>
        </table>
      </div>
    </div>`;
  const peers = await load(el);
  const add = el.querySelector("#grp-add");
  if (add) add.onclick = async () => groupModal(el, null, peers || await API.peers());
}

export default { mount(el) { return render(el); } };
