import API from "../api.js";
import UI from "../ui.js";

async function render(el) {
  const s = await API.settings();
  const row = (k, v) => `<dt>${UI.escapeHtml(k)}</dt><dd>${UI.escapeHtml(v)}</dd>`;
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Settings</h1>
        <p class="sub">Server configuration (edit config.yaml and restart to change)</p>
      </div>
    </div>
    <div class="card">
      <h2>Control server</h2>
      <dl class="kv">
        ${row("Release version", s.version)}
        ${row("Control URL (give to peers)", s.control_url)}
        ${row("Overlay range", s.overlay_cidr)}
        ${row("Mapped pools", (s.mapped_pools || []).join(", "))}
        ${row("Auto-approve new peers", s.auto_approve ? "yes" : "no")}
        ${row("Idle sign-out (minutes)", s.idle_minutes ? String(s.idle_minutes) : "off")}
        ${row("Server time (UTC)", s.server_time_utc)}
      </dl>
    </div>
    <div class="card">
      <h2>STUN server and TURN relay</h2>
      <dl class="kv">
        ${row("STUN / TURN address (UDP)", s.stun_address)}
        ${row("TURN relay", s.turn_enabled ? "enabled" : "disabled")}
        ${row("TURN public IP", s.turn_public_ip || "not set (relay gives 127.0.0.1)")}
        ${row("TURN relay ports (UDP)", s.turn_ports)}
        ${row("Active allocations", String(s.turn_allocs))}
      </dl>
      <p class="subtext">Open UDP ${UI.escapeHtml(s.stun_address.split(":").pop())} and the relay ports in the firewall.</p>
    </div>`;
}

export default { mount(el) { return render(el); } };
