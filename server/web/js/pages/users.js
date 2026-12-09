import API from "../api.js";
import UI from "../ui.js";
import Session from "../session.js";
import { passwordProblem } from "./password.js";

const ROLES = ["admin", "operator"];

// What each role may do. Keep in step with server/internal/api/server.go
// (admin(...) and op(...) routes) and ROLE_ACCESS in main.js.
const ROLE_INFO = {
  admin: {
    summary: "Full control of the VPN and the web UI.",
    can: [
      "Everything an operator can do",
      "Add, edit and delete sites, groups and access rules",
      "Add, edit and delete users; change any user's password",
      "View the settings and the audit log",
    ],
    view: [],
    no: [],
  },
  operator: {
    summary: "Daily work on devices. Cannot change who may reach what.",
    can: [
      "View the dashboard",
      "Approve, rename, tag and delete peers; choose site routers",
      "Add, edit and delete subnets of sites",
      "Create and revoke auth keys",
      "Change their own password",
    ],
    view: ["Sites", "Groups", "Access rules and the reachability matrix"],
    no: ["Users", "Settings", "Audit log"],
  },
};

function roleHint(role) {
  const r = ROLE_INFO[role];
  return r ? r.summary : "";
}

function rolesCard() {
  const list = (items) => items.length
    ? `<ul style="margin:4px 0 0; padding-left:18px;">${items.map((i) => `<li>${UI.escapeHtml(i)}</li>`).join("")}</ul>`
    : `<span class="subtext">-</span>`;
  const rows = ROLES.map((role) => {
    const r = ROLE_INFO[role];
    return `
      <tr>
        <td>${UI.roleChip(role)}<div class="subtext" style="margin-top:6px; max-width:220px;">${UI.escapeHtml(r.summary)}</div></td>
        <td>${list(r.can)}</td>
        <td>${list(r.view)}</td>
        <td>${list(r.no)}</td>
      </tr>`;
  }).join("");
  return `
    <div class="card" id="usr-roles">
      <h2>Roles</h2>
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>Role</th><th>Can change</th><th>Can only view</th><th>No access</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
    </div>`;
}

function roleField(selected) {
  return `${UI.formField("Role", "u-role", `<select id="u-role">${roleOptions(selected)}</select>`)}
    <p class="subtext" id="u-role-hint" style="margin:-8px 0 14px;">${UI.escapeHtml(roleHint(selected))}</p>`;
}

function bindRoleHint() {
  const sel = document.getElementById("u-role");
  const hint = document.getElementById("u-role-hint");
  if (sel && hint) sel.onchange = () => { hint.textContent = roleHint(sel.value); };
}
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

async function loadTable(el) {
  const users = await API.users();
  const body = document.getElementById("usr-body");
  if (!body) return;
  const me = Session.user;

  const rows = users.map((u) => {
    const isSelf = me && u.id === me.id;
    const actions = `
      <div class="toolbar-tools">
        <button class="btn btn-sm icon-only" data-edit="${u.id}" title="Edit">✎</button>
        <button class="btn btn-sm btn-primary" data-pw="${u.id}" title="Change this user's password">Change password</button>
        ${isSelf ? "" : `<button class="btn btn-sm btn-danger icon-only" data-del="${u.id}" title="Delete">🗑</button>`}
      </div>`;
    return `
      <tr class="${u.active ? "" : "muted-row"}">
        <td class="mono">${UI.escapeHtml(u.username)}${isSelf ? ' <span class="subtext">(you)</span>' : ""}</td>
        <td>${UI.escapeHtml(u.display_name || "N/A")}</td>
        <td>${UI.roleChip(u.role)}</td>
        <td>${u.active ? UI.statusChip("online").replace("Online", "Active") : UI.statusChip("offline").replace("Offline", "Disabled")}</td>
        <td class="subtext">${UI.escapeHtml(u.email) || "N/A"}</td>
        <td><div style="max-width:200px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;" title="${UI.escapeHtml(u.notes || "")}">${UI.escapeHtml(u.notes || "N/A")}</div></td>
        <td class="time">${UI.fmtTime(u.last_login || null)}</td>
        <td class="time">${UI.fmtTime(u.created_at)}</td>
        <td><div class="toolbar-tools">${actions}</div></td>
      </tr>`;
  }).join("");

  body.innerHTML = rows || UI.emptyRow(9, "No users.");

  el.querySelectorAll("[data-edit]").forEach((b) => {
    b.onclick = () => editModal(el, users.find((u) => u.id === Number(b.dataset.edit)));
  });
  el.querySelectorAll("[data-pw]").forEach((b) => {
    b.onclick = () => passwordModal(el, users.find((u) => u.id === Number(b.dataset.pw)));
  });
  el.querySelectorAll("[data-del]").forEach((b) => {
    b.onclick = async () => {
      const u = users.find((x) => x.id === Number(b.dataset.del));
      if (!u) return;
      const ok = await UI.confirmDialog("Delete user", `Delete user "${u.username}"? This cannot be undone.`, "Delete", true);
      if (!ok) return;
      try {
        await API.deleteUser(u.id);
        UI.toast("User deleted.", "ok");
        await loadTable(el);
      } catch (e) { UI.toast(e.message, "err"); }
    };
  });
}

function roleOptions(selected) {
  return ROLES.map((r) => `<option value="${r}" ${r === selected ? "selected" : ""}>${r}</option>`).join("");
}

function addModal(el) {
  const { close } = UI.modal("Add user", `
    ${UI.formField("Username", "u-user", `<input type="text" id="u-user" autocomplete="off" required>`)}
    ${UI.formField("Display name", "u-name", `<input type="text" id="u-name" autocomplete="off" placeholder="Optional">`)}
    ${UI.formField("Password (min 8 chars, not the username)", "u-pass", `<input type="password" id="u-pass" autocomplete="new-password" required>`)}
    <div class="form-row">
      <label><input type="checkbox" id="u-show" style="width:auto; margin-right:6px;">Show password</label>
    </div>
    ${UI.formField("Email", "u-email", `<input type="text" id="u-email" autocomplete="off" placeholder="Optional">`)}
    ${UI.formField("Notes", "u-notes", `<textarea id="u-notes" rows="2" placeholder="Optional"></textarea>`)}
    ${roleField("operator")}
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="u-save">Create user</button>
    </div>`);
  bindRoleHint();

  document.getElementById("u-show").onchange = (e) => {
    document.getElementById("u-pass").type = e.target.checked ? "text" : "password";
  };

  document.getElementById("u-save").onclick = async () => {
    const username = document.getElementById("u-user").value.trim();
    const display_name = document.getElementById("u-name").value.trim();
    const password = document.getElementById("u-pass").value;
    const role = document.getElementById("u-role").value;
    const email = document.getElementById("u-email").value.trim();
    const notes = document.getElementById("u-notes").value.trim();
    if (!username) return UI.toast("Username is required.", "warn");
    const problem = passwordProblem(password, username);
    if (problem) return UI.toast(problem, "warn");
    if (email && !EMAIL_RE.test(email)) return UI.toast("Email address does not look valid.", "warn");
    try {
      await API.createUser({ username, display_name: display_name || username, password, role, email, notes });
      close();
      UI.toast("User created.", "ok");
      await loadTable(el);
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

async function editModal(el, u) {
  if (!u) return;
  const all = await API.users();
  const taken = (us) => all.some((x) => x.id !== u.id && x.username.toLowerCase() === us.toLowerCase());
  const { close } = UI.modal(`Edit user "${u.username}"`, `
    ${UI.formField("Username", "u-user", `<input type="text" id="u-user" value="${UI.escapeHtml(u.username)}" autocomplete="off" required>`)}
    ${UI.formField("Display name", "u-name", `<input type="text" id="u-name" value="${UI.escapeHtml(u.display_name || "")}" autocomplete="off">`)}
    ${UI.formField("Email", "u-email", `<input type="text" id="u-email" value="${UI.escapeHtml(u.email || "")}" autocomplete="off" placeholder="Optional">`)}
    ${UI.formField("Notes", "u-notes", `<textarea id="u-notes" rows="3" placeholder="Optional">${UI.escapeHtml(u.notes || "")}</textarea>`)}
    ${roleField(u.role)}
    <div class="form-row">
      <label><input type="checkbox" id="u-active" ${u.active ? "checked" : ""} style="width:auto; margin-right:6px;">Active (can log in)</label>
    </div>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="u-save">Save</button>
    </div>`);
  bindRoleHint();

  document.getElementById("u-save").onclick = async () => {
    const username = document.getElementById("u-user").value.trim();
    const email = document.getElementById("u-email").value.trim();
    if (!username) return UI.toast("Username is required.", "warn");
    if (taken(username)) return UI.toast("That username already exists.", "warn");
    if (email && !EMAIL_RE.test(email)) return UI.toast("Email address does not look valid.", "warn");
    try {
      const updated = await API.updateUser(u.id, {
        username,
        display_name: document.getElementById("u-name").value.trim(),
        email,
        notes: document.getElementById("u-notes").value.trim(),
        role: document.getElementById("u-role").value,
        active: document.getElementById("u-active").checked,
      });
      if (Session.user && Session.user.id === u.id) {
        Session.setUser({ ...Session.user, ...updated });
      }
      close();
      UI.toast("User updated.", "ok");
      await loadTable(el);
      window.dispatchEvent(new CustomEvent("auth:changed"));
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

function passwordModal(el, u) {
  if (!u) return;
  const { close } = UI.modal(`Change password for "${u.username}"`, `
    ${UI.formField("New password (min 8 chars, not the username)", "u-pass", `<input type="password" id="u-pass" autocomplete="new-password" required>`)}
    <div class="form-row">
      <label><input type="checkbox" id="u-show" style="width:auto; margin-right:6px;">Show password</label>
    </div>
    <div class="form-actions">
      <button class="btn btn-ghost" data-close>Cancel</button>
      <button class="btn btn-primary" id="u-save">Change password</button>
    </div>`);

  document.getElementById("u-show").onchange = (e) => {
    document.getElementById("u-pass").type = e.target.checked ? "text" : "password";
  };

  document.getElementById("u-save").onclick = async () => {
    const password = document.getElementById("u-pass").value;
    const problem = passwordProblem(password, u.username);
    if (problem) return UI.toast(problem, "warn");
    try {
      await API.setUserPassword(u.id, { password });
      close();
      UI.toast("Password changed.", "ok");
    } catch (e) { UI.toast(e.message, "err"); }
  };
}

async function render(el) {
  el.innerHTML = `
    <div class="page-head">
      <div>
        <h1>Users</h1>
        <p class="sub">Manage admin and operator accounts</p>
      </div>
      <div class="actions">
        <button class="btn btn-primary" id="usr-add">＋ Add user</button>
      </div>
    </div>

    <div class="card">
      <div class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Username</th>
              <th>Display name</th>
              <th>Role</th>
              <th>Status</th>
              <th>Email</th>
              <th>Notes</th>
              <th>Last login</th>
              <th>Created</th>
              <th></th>
            </tr>
          </thead>
          <tbody id="usr-body"></tbody>
        </table>
      </div>
    </div>
    ${rolesCard()}
  `;

  document.getElementById("usr-add").onclick = () => addModal(el);
  await loadTable(el);
}

export default { mount(el) { return render(el); } };