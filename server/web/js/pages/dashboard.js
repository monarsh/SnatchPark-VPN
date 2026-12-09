import API from "../api.js";
import UI from "../ui.js";
import { pollEvery } from "../main.js";

async function render(el) {
  // Schedule the next poll before the request, so a network error can't stop it.
  pollEvery(5000, () => render(el));
  const [d, peers] = await Promise.all([API.dashboard(), API.peers()]);
  const p = d.peers || {};
  const paths = d.paths || {};

  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Dashboard</h1>
        <p class="sub">VPN network overview</p>
      </div>
    </div>

    <div class="stat-grid">
      <div class="stat"><div class="label">Peers (total)</div><div class="value info">${p.total || 0}</div></div>
      <div class="stat"><div class="label">Online</div><div class="value ok">${p.online || 0}</div></div>
      <div class="stat"><div class="label">Waiting approval</div><div class="value warn">${p.pending || 0}</div></div>
      <div class="stat"><div class="label">Site routers</div><div class="value info">${p.routers || 0}</div></div>
      <div class="stat"><div class="label">Sites / Subnets</div><div class="value info">${d.sites || 0} / ${d.subnets || 0}</div></div>
      <div class="stat"><div class="label">Direct paths</div><div class="value ok">${paths.direct || 0}</div></div>
      <div class="stat"><div class="label">Relay paths</div><div class="value warn">${paths.relay || 0}</div></div>
      <div class="stat"><div class="label">TURN allocations</div><div class="value info">${d.relay ? d.relay.allocations : 0}</div></div>
    </div>

    <div class="card">
      <h2>Peers</h2>
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr><th>Name</th><th>Overlay IP</th><th>OS</th><th>Site router</th><th>Status</th><th>Paths</th><th>Last seen</th></tr>
          </thead>
          <tbody>${peers.map((x) => `
            <tr class="${x.approved ? "" : "muted-row"}">
              <td class="mono">${UI.escapeHtml(x.name)}</td>
              <td class="mono">${UI.escapeHtml(x.overlay_ip)}</td>
              <td>${UI.escapeHtml(x.os || "N/A")}</td>
              <td>${x.site_name ? `<span class="chip ok">${UI.escapeHtml(x.site_name)}</span>` : "—"}</td>
              <td>${x.approved ? UI.statusChip(x.online ? "online" : "offline") : UI.statusChip("waiting")}</td>
              <td>${pathSummary(x, peers)}</td>
              <td class="time">${UI.fmtTime(x.last_seen)}</td>
            </tr>`).join("") || UI.emptyRow(7, "No peers yet. Create an auth key and enroll a peer.")}
          </tbody>
        </table>
      </div>
    </div>`;
}

export function pathSummary(peer, peers) {
  const names = Object.fromEntries(peers.map((p) => [p.id, p.name]));
  const list = (peer.paths || []).filter((x) => x.path && x.path !== "none");
  if (!peer.online || !list.length) return `<span class="subtext">—</span>`;
  return `<div class="chips">${list.map((x) =>
    `<span class="chip ${x.path === "direct" ? "ok" : "warn"}" title="${UI.escapeHtml(x.addr || "")}">${UI.escapeHtml(names[x.peer_id] || x.peer_id)}: ${x.path}${x.latency_ms ? ` ${x.latency_ms}ms` : ""}</span>`).join("")}</div>`;
}

export default { mount(el) { return render(el); } };
