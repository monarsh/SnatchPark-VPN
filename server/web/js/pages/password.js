import API from "../api.js";
import UI from "../ui.js";
import Session from "../session.js";

// The same rules the server applies (auth.password_problem); the server has
// the final say.
export const MIN_PASSWORD_LEN = 8;
export function passwordProblem(password, username) {
  if (password.length < MIN_PASSWORD_LEN) return `Password must be at least ${MIN_PASSWORD_LEN} characters.`;
  if (password.trim().toLowerCase() === String(username || "").trim().toLowerCase()) {
    return "Password must not be the same as the username.";
  }
  return null;
}

// Change your own password. With must_change_password set this is the only
// screen the user can see: the sidebar navigation is hidden and the server
// refuses every other request until the change is made.
async function render(el) {
  const user = Session.user || {};
  const forced = !!user.must_change_password;
  el.innerHTML = `
    <div class="page-head"><h1>${forced ? "Choose a new password" : "Change password"}</h1></div>
    <div class="card" style="max-width:460px;">
      ${forced ? `<p class="subtext" id="pw-forced">You are signed in as <strong>${UI.escapeHtml(user.username)}</strong> with a default password.
        Choose a new password to continue.</p>` : ""}
      <form id="pw-form">
        ${UI.formField("Current password", "pw-current", `<input type="password" id="pw-current" autocomplete="current-password" required>`)}
        ${UI.formField(`New password (min ${MIN_PASSWORD_LEN} chars, not your username)`, "pw-new", `<input type="password" id="pw-new" autocomplete="new-password" required>`)}
        ${UI.formField("Repeat new password", "pw-repeat", `<input type="password" id="pw-repeat" autocomplete="new-password" required>`)}
        <div class="form-row">
          <label><input type="checkbox" id="pw-show" style="width:auto; margin-right:6px;">Show passwords</label>
        </div>
        <div class="form-actions">
          ${forced ? "" : `<a class="btn btn-ghost" href="#/dashboard">Cancel</a>`}
          <button class="btn btn-primary" id="pw-save" type="submit">Change password</button>
        </div>
      </form>
    </div>`;

  const ids = ["pw-current", "pw-new", "pw-repeat"];
  el.querySelector("#pw-show").onchange = (e) => {
    ids.forEach((id) => { el.querySelector(`#${id}`).type = e.target.checked ? "text" : "password"; });
  };
  const save = el.querySelector("#pw-save");
  el.querySelector("#pw-form").onsubmit = async (e) => {
    e.preventDefault();
    const current = el.querySelector("#pw-current").value;
    const next = el.querySelector("#pw-new").value;
    if (next !== el.querySelector("#pw-repeat").value) return UI.toast("The new passwords do not match.", "warn");
    const problem = passwordProblem(next, user.username);
    if (problem) return UI.toast(problem, "warn");
    if (next === current) return UI.toast("The new password must be different from the current one.", "warn");
    save.disabled = true;
    try {
      const res = await API.changePassword({ current_password: current, new_password: next });
      Session.setUser(res.user);
      UI.toast("Password changed.", "ok");
      window.dispatchEvent(new CustomEvent("auth:changed"));
      location.hash = "#/dashboard";
    } catch (err) {
      UI.toast(err.message.replace(/^\d+: /, ""), "err");
    } finally {
      save.disabled = false;
    }
  };
  el.querySelector("#pw-current").focus();
}

export default { mount(el) { return render(el); } };
