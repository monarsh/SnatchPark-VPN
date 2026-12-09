import API from "../api.js";
import UI from "../ui.js";

async function render(el) {
  const rows = await API.audit();
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Audit Log</h1>
        <p class="sub">The last 500 changes</p>
      </div>
    </div>
    <div class="card">
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Time</th><th>User</th><th>Action</th><th>Detail</th></tr></thead>
          <tbody>${rows.map((r) => `
            <tr>
              <td class="time">${UI.fmtTime(r.at)}</td>
              <td class="mono">${UI.escapeHtml(r.username)}</td>
              <td><span class="chip dim">${UI.escapeHtml(r.action)}</span></td>
              <td class="subtext">${UI.escapeHtml(r.detail || "—")}</td>
            </tr>`).join("") || UI.emptyRow(4, "No entries.")}
          </tbody>
        </table>
      </div>
    </div>`;
}

export default { mount(el) { return render(el); } };
