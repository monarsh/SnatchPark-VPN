import API from "../api.js";
import UI from "../ui.js";
import Session from "../session.js";

// Moves an IPv4 address from one CIDR into another, keeping the host bits.
export function translate(ip, fromCidr, toCidr) {
  const toInt = (s) => s.split(".").reduce((a, o) => (a * 256) + Number(o), 0);
  const toStr = (n) => [24, 16, 8, 0].map((s) => Math.floor(n / 2 ** s) % 256).join(".");
  const [fromNet, bitsStr] = fromCidr.split("/");
  const [toNet] = toCidr.split("/");
  const bits = Number(bitsStr);
  const size = 2 ** (32 - bits);
  const a = toInt(ip);
  const base = toInt(fromNet);
  if (!/^\d+\.\d+\.\d+\.\d+$/.test(ip) || a < base || a >= base + size) return null;
  return toStr(toInt(toNet) + (a - base));
}

async function load(el) {
  const [sites, subnets, peers] = await Promise.all([API.sites(), API.subnets(), API.peers()]);
  const box = el.querySelector("#sites-box");
  if (!box) return;
  const admin = Session.isAdmin();

  box.innerHTML = sites.map((s) => {
    const rows = subnets.filter((n) => n.site_id === s.id).map((n) => `
      <tr>
        <td>${UI.escapeHtml(n.name || "—")}</td>
        <td class="mono">${UI.escapeHtml(n.real_cidr)}</td>
        <td class="mono">${UI.escapeHtml(n.mapped_cidr)}</td>
        <td>${n.router_name ? `<span class="chip info">${UI.escapeHtml(n.router_name)}</span>` : `<span class="chip err">No router</span>`}</td>
        <td class="time">${UI.fmtTime(n.created_at)}</td>
        <td><div class="toolbar-tools">
          <button class="btn btn-sm icon-only" data-edit-subnet="${n.id}" title="Edit">✎</button>
          <button class="btn btn-sm btn-danger icon-only" data-del-subnet="${n.id}" title="Delete">🗑</button>
        </div></td>
      </tr>`).join("");
    return `
      <div class="card">
        <div class="page-head" style="margin-bottom:12px;">
          <div>
            <h2 style="margin:0 0 4px;">${UI.escapeHtml(s.name)}</h2>
            <p class="sub">${UI.escapeHtml(s.description || "")}
              ${s.intra_site ? `<span class="chip ok">subnets talk inside site</span>` : `<span class="chip dim">no intra-site traffic</span>`}
              ${s.snat ? `<span class="chip info">SNAT to LAN</span>` : `<span class="chip dim">no SNAT</span>`}
              <span class="chip dim">${s.routers} router(s)</span></p>
          </div>
          <div class="actions">
            <button class="btn btn-sm btn-primary" data-add-subnet="${s.id}">＋ Add subnet</button>
            <button class="btn btn-sm" data-reach="${s.id}">Find address</button>
            ${admin ? `<button class="btn btn-sm icon-only" data-edit-site="${s.id}" title="Edit site">✎</button>
            <button class="btn btn-sm btn-danger icon-only" data-del-site="${s.id}" title="Delete site">🗑</button>` : ""}
          </div>
        </div>
        <div class="table-wrap">
          <table class="data-table">
            <thead><tr><th>Name</th><th>Real CIDR (LAN)</th><th>Mapped CIDR (peers use)</th><th>Router</th><th>Created</th><th></th></tr></thead>
            <tbody>${rows || UI.emptyRow(6, "No subnets. Add one.")}</tbody>
          </table>
        </div>
      </div>`;
  }).join("") || `<div class="card"><p class="table-empty">No sites yet.${admin ? " Add one, for example \"System A\"." : ""}</p></div>`;

  const site = (id) => sites.find((s) => s.id === Number(id));
  const subnet = (id) => subnets.find((n) => n.id === Number(id));
  box.querySelectorAll("[data-add-subnet]").forEach((b) => { b.onclick = () => subnetModal(el, site(b.dataset.addSubnet), null, peers); });
  box.querySelectorAll("[data-edit-subnet]").forEach((b) => {
    b.onclick = () => { const n = subnet(b.dataset.editSubnet); subnetModal(el, site(n.site_id), n, peers); };
  });
  box.querySelectorAll("[data-del-subnet]").forEach((b) => {
    b.onclick = async () => {
      const n = subnet(b.dataset.delSubnet);
      if (!await UI.confirmDialog("Delete subnet", `Delete subnet ${n.real_cidr} of ${n.site_name}? Rules that name it lose it.`, "Delete", true)) return;
      try { await API.deleteSubnet(n.id); UI.toast("Subnet deleted.", "ok"); await load(el); } catch (e) { UI.toast(e.message, "err"); }
    };
  });
  box.querySelectorAll("[data-edit-site]").forEach((b) => { b.onclick = () => siteModal(el, site(b.dataset.editSite)); });
  box.querySelectorAll("[data-del-site]").forEach((b) => {
    b.onclick = async () => {
      const s = site(b.dataset.delSite);
      if (!await UI.confirmDialog("Delete site", `Delete site "${s.name}" and all its subnets? Its routers become normal peers.`, "Delete", true)) return;
      try { await API.deleteSite(s.id); UI.toast("Site deleted.", "ok"); await load(el); } catch (e) { UI.toast(e.message, "err"); }
    };
  });
  box.querySelectorAll("[data-reach]").forEach((b) => {
    b.onclick = () => reachModal(site(b.dataset.reach), subnets.filter((n) => n.site_id === Number(b.dataset.reach)));
  });
}

function siteModal(el, s) {
  const isNew = !s;
  s = s || { name: "", description: "", intra_site: true, snat: true };
  const { close } = UI.modal(isNew ? "Add site" : `Edit site "${s.name}"`, `
    ${UI.formField("Name", "s-name", `<input type="text" id="s-name" value="${UI.escapeHtml(s.name)}" placeholder="System A">`)}
    ${UI.formField("Description", "s-desc", `<input type="text" id="s-desc" value="${UI.escapeHtml(s.description)}" placeholder="Optional">`)}
    <div class="form-row"><label><input type="checkbox" id="s-intra" ${s.intra_site ? "checked" : ""} style="width:auto; margin-right:6px;">Subnets of this site can talk to each other over the VPN</label></div>
    <div class="form-row"><label><input type="checkbox" id="s-snat" ${s.snat ? "checked" : ""} style="width:auto; margin-right:6px;">SNAT: LAN hosts see the router address (no LAN routes needed)</label></div>
    <p class="subtext">Sites never talk to other sites unless a rule allows it.</p>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="s-save">${isNew ? "Create site" : "Save"}</button>
    </div>`);
  document.getElementById("s-save").onclick = async () => {
    const body = {
      name: document.getElementById("s-name").value.trim(),
      description: document.getElementById("s-desc").value.trim(),
      intra_site: document.getElementById("s-intra").checked,
      snat: document.getElementById("s-snat").checked,
    };
    if (!body.name) return UI.toast("Name is required.", "warn");
    try {
      if (isNew) await API.createSite(body); else await API.updateSite(s.id, body);
      close();
      UI.toast(isNew ? "Site created." : "Site updated.", "ok");
      await load(el);
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

function subnetModal(el, site, n, peers) {
  const isNew = !n;
  n = n || { name: "", real_cidr: "", mapped_cidr: "", router_peer_id: 0 };
  const candidates = peers.filter((p) => p.approved && (!p.site_id || p.site_id === site.id));
  const opts = [`<option value="0">— none —</option>`].concat(candidates.map((p) =>
    `<option value="${p.id}" ${p.id === n.router_peer_id ? "selected" : ""}>${UI.escapeHtml(p.name)} (${UI.escapeHtml(p.overlay_ip)})</option>`)).join("");
  const { close } = UI.modal(isNew ? `Add subnet to "${site.name}"` : `Edit subnet ${n.real_cidr}`, `
    ${UI.formField("Name", "n-name", `<input type="text" id="n-name" value="${UI.escapeHtml(n.name)}" placeholder="Optional, for example CCTV LAN">`)}
    ${UI.formField("Real CIDR (the LAN behind the router)", "n-real", `<input type="text" id="n-real" class="mono" value="${UI.escapeHtml(n.real_cidr)}" placeholder="10.0.0.0/8">`)}
    ${UI.formField("Mapped CIDR (empty = choose automatically)", "n-mapped", `<input type="text" id="n-mapped" class="mono" value="${UI.escapeHtml(n.mapped_cidr)}" placeholder="auto">`)}
    ${UI.formField("Router peer", "n-router", `<select id="n-router">${opts}</select>`)}
    <p class="subtext">Two sites can use the same real CIDR. Peers reach each site through its own mapped CIDR, so the sites stay apart.</p>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="n-save">${isNew ? "Add subnet" : "Save"}</button>
    </div>`);
  document.getElementById("n-save").onclick = async () => {
    const body = {
      site_id: site.id,
      name: document.getElementById("n-name").value.trim(),
      real_cidr: document.getElementById("n-real").value.trim(),
      mapped_cidr: document.getElementById("n-mapped").value.trim(),
      router_peer_id: Number(document.getElementById("n-router").value),
    };
    if (!body.real_cidr) return UI.toast("Real CIDR is required.", "warn");
    try {
      const res = isNew ? await API.createSubnet(body) : await API.updateSubnet(n.id, body);
      close();
      UI.toast(isNew ? `Subnet added: ${res.real_cidr} is reached at ${res.mapped_cidr}.` : "Subnet updated.", "ok", 6000);
      await load(el);
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

function reachModal(site, subnets) {
  UI.modal(`Find address in "${site.name}"`, `
    ${UI.formField("LAN address of the host", "r-ip", `<input type="text" id="r-ip" class="mono" placeholder="10.1.2.3">`)}
    <div id="r-out" class="cmd-box">Type a LAN address.</div>
    <div class="form-actions"><button class="btn btn-ghost" data-close>Close</button></div>`);
  const out = document.getElementById("r-out");
  document.getElementById("r-ip").oninput = (e) => {
    const ip = e.target.value.trim();
    const hits = subnets.map((n) => [n, translate(ip, n.real_cidr, n.mapped_cidr)]).filter(([, m]) => m);
    out.textContent = hits.length
      ? hits.map(([n, m]) => `Peers reach ${ip} at ${m}   (subnet ${n.real_cidr} → ${n.mapped_cidr})`).join("\n")
      : "No subnet of this site contains that address.";
  };
  document.getElementById("r-ip").focus();
}

async function render(el) {
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Sites &amp; Subnets</h1>
        <p class="sub">Local networks behind site routers. Each subnet gets a unique mapped range.</p>
      </div>
      <div class="actions">${Session.isAdmin() ? `<button class="btn btn-primary" id="site-add">＋ Add site</button>` : ""}</div>
    </div>
    <div id="sites-box"></div>`;
  const add = el.querySelector("#site-add");
  if (add) add.onclick = () => siteModal(el, null);
  await load(el);
}

export default { mount(el) { return render(el); } };
