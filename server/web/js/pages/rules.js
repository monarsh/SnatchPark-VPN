import API from "../api.js";
import UI from "../ui.js";
import Session from "../session.js";

// Lookup tables used to show selectors by name.
async function loadNames() {
  const [peers, groups, sites, subnets, keys, rules] = await Promise.all([
    API.peers(), API.groups(), API.sites(), API.subnets(),
    API.authKeys().catch(() => []), API.rules().catch(() => []),
  ]);
  // Tags of peers, of auth keys (peers that will join) and of rules.
  const ruleTags = rules.flatMap((r) => [...r.src, ...r.dst]).filter((x) => x.startsWith("tag:")).map((x) => x.slice(4));
  const tags = [...new Set([
    ...peers.flatMap((p) => p.tags || []),
    ...keys.filter((k) => !k.revoked).flatMap((k) => k.tags || []),
    ...ruleTags,
  ])].sort();
  return {
    peers, groups, sites, subnets, tags,
    names: {
      peer: Object.fromEntries(peers.map((p) => [p.id, p.name])),
      group: Object.fromEntries(groups.map((g) => [g.id, g.name])),
      site: Object.fromEntries(sites.map((s) => [s.id, s.name])),
      subnet: Object.fromEntries(subnets.map((n) => [n.id, `${n.site_name} ${n.real_cidr}`])),
      tag: Object.fromEntries(tags.map((t) => [t, t])),
    },
  };
}

function portsText(r) {
  if (r.proto === "icmp" || !r.ports || !r.ports.length) return r.proto === "any" ? "all" : `${r.proto} all ports`;
  return `${r.proto} ${r.ports.map((p) => (p.first === p.last ? p.first : `${p.first}-${p.last}`)).join(", ")}`;
}

function parsePorts(text) {
  const out = [];
  for (const part of text.split(",").map((s) => s.trim()).filter(Boolean)) {
    const m = /^(\d+)(?:-(\d+))?$/.exec(part);
    if (!m) throw new Error(`Bad port "${part}". Use 22, 80-90.`);
    const first = Number(m[1]);
    const last = Number(m[2] || m[1]);
    if (first < 1 || last > 65535 || last < first) throw new Error(`Bad port range "${part}".`);
    out.push({ first, last });
  }
  return out;
}

async function loadTable(el, ctx) {
  const rules = await API.rules();
  const body = el.querySelector("#rule-body");
  if (!body) return;
  const admin = Session.isAdmin();
  body.innerHTML = rules.map((r) => `
    <tr class="${r.enabled ? "" : "muted-row"}">
      <td class="mono">#${r.id}</td>
      <td>${UI.escapeHtml(r.name || "—")}</td>
      <td><div class="chips">${r.src.map((s) => UI.selectorLabel(s, ctx.names)).join("")}</div></td>
      <td>→</td>
      <td><div class="chips">${r.dst.map((s) => UI.selectorLabel(s, ctx.names)).join("")}</div></td>
      <td class="mono">${UI.escapeHtml(portsText(r))}</td>
      <td>${r.enabled ? UI.statusChip("active") : `<span class="chip dim">Disabled</span>`}</td>
      <td>${admin ? `<div class="toolbar-tools">
        <button class="btn btn-sm icon-only" data-edit="${r.id}" title="Edit">✎</button>
        <button class="btn btn-sm btn-danger icon-only" data-del="${r.id}" title="Delete">🗑</button></div>` : ""}</td>
    </tr>`).join("") || UI.emptyRow(8, "No rules. Nothing can talk until you add a rule.");

  const find = (id) => rules.find((r) => r.id === Number(id));
  el.querySelectorAll("[data-edit]").forEach((b) => { b.onclick = () => ruleModal(el, ctx, find(b.dataset.edit)); });
  el.querySelectorAll("[data-del]").forEach((b) => {
    b.onclick = async () => {
      if (!await UI.confirmDialog("Delete rule", `Delete rule #${b.dataset.del}?`, "Delete", true)) return;
      try { await API.deleteRule(b.dataset.del); UI.toast("Rule deleted.", "ok"); await refresh(el); } catch (e) { UI.toast(e.message, "err"); }
    };
  });
}

function pickList(id, ctx, selected) {
  const item = (sel, label, hint) => `<label><input type="checkbox" value="${UI.escapeHtml(sel)}" ${selected.includes(sel) ? "checked" : ""}>
    ${label}<span class="hint">${UI.escapeHtml(hint || "")}</span></label>`;
  const items = [
    item("*", `<span class="chip violet">everyone</span>`, "all peers and subnets"),
    ...ctx.groups.map((g) => item(`group:${g.id}`, UI.selectorLabel(`group:${g.id}`, ctx.names), `${g.members.length} member(s)`)),
    ...ctx.sites.map((s) => item(`site:${s.id}`, UI.selectorLabel(`site:${s.id}`, ctx.names), "routers + all subnets")),
    ...ctx.subnets.map((n) => item(`subnet:${n.id}`, UI.selectorLabel(`subnet:${n.id}`, ctx.names), n.mapped_cidr)),
    ...ctx.tags.map((t) => item(`tag:${t}`, UI.selectorLabel(`tag:${t}`, ctx.names), "")),
    ...ctx.peers.map((p) => item(`peer:${p.id}`, UI.selectorLabel(`peer:${p.id}`, ctx.names), p.overlay_ip)),
  ];
  return `<div class="pick-list" id="${id}">${items.join("")}</div>
    <input type="text" id="${id}-tags" class="mono" style="margin-top:6px;" placeholder="Other tags, for example livetest, car">`;
}

function ruleModal(el, ctx, r) {
  const isNew = !r;
  r = r || { name: "", src: [], dst: [], proto: "any", ports: [], enabled: true };
  const ports = (r.ports || []).map((p) => (p.first === p.last ? p.first : `${p.first}-${p.last}`)).join(", ");
  const { close } = UI.modal(isNew ? "Add rule" : `Edit rule #${r.id}`, `
    ${UI.formField("Name", "r-name", `<input type="text" id="r-name" value="${UI.escapeHtml(r.name)}" placeholder="Optional, for example Admins to all sites">`)}
    <div class="grid-2">
      <div class="form-row"><label>From (source)</label>${pickList("r-src", ctx, r.src)}</div>
      <div class="form-row"><label>To (destination)</label>${pickList("r-dst", ctx, r.dst)}</div>
    </div>
    <div class="grid-2">
      ${UI.formField("Protocol", "r-proto", `<select id="r-proto">${["any", "tcp", "udp", "icmp"].map((p) => `<option ${p === r.proto ? "selected" : ""}>${p}</option>`).join("")}</select>`)}
      ${UI.formField("Ports (empty = all)", "r-ports", `<input type="text" id="r-ports" class="mono" value="${UI.escapeHtml(ports)}" placeholder="22, 443, 8000-8100">`)}
    </div>
    <div class="form-row"><label><input type="checkbox" id="r-enabled" ${r.enabled ? "checked" : ""} style="width:auto; margin-right:6px;">Enabled</label></div>
    <p class="subtext">A rule lets the source open connections to the destination. Replies are allowed. Everything else is blocked.</p>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="r-save">${isNew ? "Create rule" : "Save"}</button>
    </div>`, { wide: true });
  document.getElementById("r-save").onclick = async () => {
    const pick = (id) => {
      const out = [...document.querySelectorAll(`#${id} input:checked`)].map((i) => i.value);
      for (const t of document.getElementById(`${id}-tags`).value.split(",").map((x) => x.trim()).filter(Boolean)) {
        if (!/^[A-Za-z0-9_.-]+$/.test(t)) throw new Error(`Bad tag "${t}". Use letters, digits, - _ and . only.`);
        if (!out.includes(`tag:${t}`)) out.push(`tag:${t}`);
      }
      return out;
    };
    let portList;
    try { portList = parsePorts(document.getElementById("r-ports").value); } catch (e) { return UI.toast(e.message, "warn"); }
    let src, dst;
    try { src = pick("r-src"); dst = pick("r-dst"); } catch (e) { return UI.toast(e.message, "warn"); }
    const body = {
      name: document.getElementById("r-name").value.trim(),
      src,
      dst,
      proto: document.getElementById("r-proto").value,
      ports: portList,
      enabled: document.getElementById("r-enabled").checked,
    };
    if (!body.src.length || !body.dst.length) return UI.toast("Choose at least one source and one destination.", "warn");
    try {
      if (isNew) await API.createRule(body); else await API.updateRule(r.id, body);
      close();
      UI.toast(isNew ? "Rule created." : "Rule updated.", "ok");
      await refresh(el);
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

async function loadMatrix(el) {
  const m = await API.matrix();
  const box = el.querySelector("#matrix-box");
  if (!box) return;
  if (!m.entities || !m.entities.length) {
    box.innerHTML = `<p class="table-empty">No approved peers or routed subnets yet.</p>`;
    return;
  }
  const head = m.entities.map((e) => `<th class="col-head" title="${UI.escapeHtml(e.key)}">${UI.escapeHtml(e.label)}</th>`).join("");
  const rows = m.entities.map((src, i) => `<tr><th class="row-head">${e2(src)}</th>${m.cells[i].map((c, j) =>
    (i === j ? `<td class="self"></td>` : `<td class="${c ? "yes" : "no"}">${c ? "✓" : "·"}</td>`)).join("")}</tr>`).join("");
  box.innerHTML = `<div class="matrix-wrap"><table class="matrix"><thead><tr><th>From \\ To</th>${head}</tr></thead><tbody>${rows}</tbody></table></div>`;
  function e2(e) { return `<span class="chip ${e.kind === "peer" ? "info" : "ok"}">${UI.escapeHtml(e.label)}</span>`; }
}

let current = null;
async function refresh(el) {
  current = await loadNames();
  await loadTable(el, current);
  await loadMatrix(el);
}

async function render(el) {
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Access Rules</h1>
        <p class="sub">Deny by default. Each rule allows a source to reach a destination.</p>
      </div>
      <div class="actions">${Session.isAdmin() ? `<button class="btn btn-primary" id="rule-add">＋ Add rule</button>` : ""}</div>
    </div>
    <div class="card">
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>ID</th><th>Name</th><th>From</th><th></th><th>To</th><th>Protocol / ports</th><th>Status</th><th></th></tr></thead>
          <tbody id="rule-body"></tbody>
        </table>
      </div>
    </div>
    <div class="card">
      <h2>Reachability (any protocol)</h2>
      <p class="subtext" style="margin-top:-8px;">✓ = the row can open a connection to the column. Sites with the same LAN range stay apart unless a rule joins them.</p>
      <div id="matrix-box"></div>
    </div>`;
  const add = el.querySelector("#rule-add");
  if (add) add.onclick = () => ruleModal(el, current, null);
  await refresh(el);
}

export default { mount(el) { return render(el); } };
