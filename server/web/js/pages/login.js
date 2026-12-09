import API from "../api.js";
import UI from "../ui.js";
import Session from "../session.js";

async function render(el) {
  el.innerHTML = `
    <div class="login-wrap">
      <div class="login-card">
        <div class="login-brand">
          <img class="brand-logo" src="img/snatchpark-logo.png" alt="Snatch Park">
          <div>
            <strong>SnatchPark</strong>
            <span>VPN Network</span>
          </div>
        </div>
        <form id="login-form">
          <div class="form-row">
            <label for="lg-user">Username</label>
            <input type="text" id="lg-user" autocomplete="username" required>
          </div>
          <div class="form-row">
            <label for="lg-pass">Password</label>
            <input type="password" id="lg-pass" autocomplete="current-password" required>
          </div>
          <button class="btn btn-primary" style="width:100%; justify-content:center;" id="lg-go" type="submit">Sign in</button>
        </form>
      </div>
    </div>
  `;

  const form = document.getElementById("login-form");
  const go = document.getElementById("lg-go");
  form.onsubmit = async (e) => {
    e.preventDefault();
    go.disabled = true;
    try {
      const res = await API.login({
        username: document.getElementById("lg-user").value.trim(),
        password: document.getElementById("lg-pass").value,
      });
      Session.setUser(res.user);
      Session.idleMinutes = res.idle_minutes || 0;
      window.dispatchEvent(new CustomEvent("auth:changed"));
      UI.toast(`Welcome, ${res.user.display_name || res.user.username}.`, "ok");
      location.hash = "#/dashboard";
    } catch (err) {
      if (err.offline) UI.toast(err.message, "err");
      else UI.toast(err.message, "err");
    } finally {
      go.disabled = false;
    }
  };
}

export default { mount(el) { return render(el); } };