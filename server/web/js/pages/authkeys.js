import API from "../api.js";
import UI from "../ui.js";

function keyState(k) {
  if (k.revoked) return "revoked";
  if (k.expires_at && new Date(k.expires_at) < new Date()) return "expired";
  if (!k.reusable && k.used_count > 0) return "used";
  return "active";
}

async function load(el) {
  const keys = await API.authKeys();
  const body = el.querySelector("#key-body");
  if (!body) return;
  body.innerHTML = keys.map((k) => {
    const st = keyState(k);
    return `
    <tr class="${st === "active" ? "" : "muted-row"}">
      <td class="mono">${UI.escapeHtml(k.prefix)}…</td>
      <td>${UI.escapeHtml(k.description || "—")}</td>
      <td>${k.reusable ? `<span class="chip info">Reusable</span>` : `<span class="chip dim">One use</span>`}</td>
      <td>${k.pre_approved ? `<span class="chip ok">Pre-approved</span>` : `<span class="chip warn">Needs approval</span>`}</td>
      <td><div class="chips">${k.tags.map((t) => `<span class="chip violet">${UI.escapeHtml(t)}</span>`).join("") || "—"}</div></td>
      <td>${k.used_count}</td>
      <td class="time">${k.expires_at ? UI.fmtTime(k.expires_at) : "Never"}</td>
      <td>${UI.statusChip(st)}</td>
      <td class="subtext">${UI.escapeHtml(k.created_by)}<div class="time">${UI.fmtTime(k.created_at)}</div></td>
      <td>${st === "active" ? `<button class="btn btn-sm btn-danger" data-revoke="${k.id}">Revoke</button>` : ""}</td>
    </tr>`;
  }).join("") || UI.emptyRow(10, "No auth keys.");
  el.querySelectorAll("[data-revoke]").forEach((b) => {
    b.onclick = async () => {
      if (!await UI.confirmDialog("Revoke key", "Revoke this key? Peers already enrolled stay.", "Revoke", true)) return;
      try { await API.revokeAuthKey(b.dataset.revoke); UI.toast("Key revoked.", "ok"); await load(el); } catch (e) { UI.toast(e.message, "err"); }
    };
  });
}

function addModal(el) {
  const { close } = UI.modal("Create auth key", `
    ${UI.formField("Description", "k-desc", `<input type="text" id="k-desc" placeholder="Optional, for example car units batch 3">`)}
    ${UI.formField("Tags given to new peers (comma separated)", "k-tags", `<input type="text" id="k-tags" placeholder="for example car">`)}
    ${UI.formField("Expires after (hours, 0 = never)", "k-exp", `<input type="number" id="k-exp" value="24" min="0">`)}
    <div class="form-row"><label><input type="checkbox" id="k-reuse" style="width:auto; margin-right:6px;">Reusable (enroll many peers)</label></div>
    <div class="form-row"><label><input type="checkbox" id="k-pre" style="width:auto; margin-right:6px;">Pre-approved (peers join without admin approval)</label></div>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="k-save">Create key</button>
    </div>`);
  document.getElementById("k-save").onclick = async () => {
    try {
      const k = await API.createAuthKey({
        description: document.getElementById("k-desc").value.trim(),
        tags: document.getElementById("k-tags").value.split(",").map((t) => t.trim()).filter(Boolean),
        expires_hours: Number(document.getElementById("k-exp").value) || 0,
        reusable: document.getElementById("k-reuse").checked,
        pre_approved: document.getElementById("k-pre").checked,
      });
      close();
      await load(el);
      showKey(k);
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

function showKey(k) {
  const server = window.location.origin + API.url("");
  const cmd = `sudo spvpn login --server ${server} --authkey ${k.key}\nsudo systemctl enable --now spvpn`;
  UI.modal("Auth key created", `
    <p>Copy the key now. The server keeps only a hash: you cannot see it again.</p>
    <div class="key-box" id="k-value">${UI.escapeHtml(k.key)}</div>
    <div class="form-actions" style="margin-top:10px;"><button class="btn btn-sm" id="k-copy">Copy key</button></div>
    <h3 style="font-size:14px;">Linux</h3>
    <div class="cmd-box">${UI.escapeHtml(cmd)}</div>
    <div class="form-actions" style="margin-top:10px;"><button class="btn btn-sm" id="k-copy-cmd">Copy commands</button></div>
    <p class="subtext">Other platforms: enter the server address <span class="mono">${UI.escapeHtml(server)}</span> and this key in the app.</p>
    <div class="form-actions"><button class="btn btn-primary" data-close>Done</button></div>`, { wide: true });
  document.getElementById("k-copy").onclick = () => UI.copyText(k.key);
  document.getElementById("k-copy-cmd").onclick = () => UI.copyText(cmd);
}

async function render(el) {
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Auth Keys</h1>
        <p class="sub">Keys to enroll new peers</p>
      </div>
      <div class="actions"><button class="btn btn-primary" id="key-add">＋ Create key</button></div>
    </div>
    <div class="card">
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Key</th><th>Description</th><th>Use</th><th>Approval</th><th>Tags</th><th>Used</th><th>Expires</th><th>Status</th><th>Created</th><th></th></tr></thead>
          <tbody id="key-body"></tbody>
        </table>
      </div>
    </div>`;
  el.querySelector("#key-add").onclick = () => addModal(el);
  await load(el);
}

export default { mount(el) { return render(el); } };
