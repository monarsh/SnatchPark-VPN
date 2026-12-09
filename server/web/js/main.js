import API from "./api.js";
import UI from "./ui.js";
import Session from "./session.js";

import Dashboard from "./pages/dashboard.js";
import Peers from "./pages/peers.js";
import Sites from "./pages/sites.js";
import Groups from "./pages/groups.js";
import Rules from "./pages/rules.js";
import AuthKeys from "./pages/authkeys.js";
import Users from "./pages/users.js";
import Setting from "./pages/setting.js";
import Audit from "./pages/audit.js";
import Login from "./pages/login.js";
import Password from "./pages/password.js";
import { startIdleWatch } from "./idle.js";

const ROUTES = {
  dashboard: Dashboard,
  peers: Peers,
  sites: Sites,
  groups: Groups,
  rules: Rules,
  authkeys: AuthKeys,
  users: Users,
  setting: Setting,
  audit: Audit,
  password: Password,
};

const ROLE_ACCESS = {
  // Operators manage peers, subnets and auth keys; they only view groups and rules.
  dashboard: ["admin", "operator"],
  peers: ["admin", "operator"],
  sites: ["admin", "operator"],
  groups: ["admin", "operator"],
  rules: ["admin", "operator"],
  authkeys: ["admin", "operator"],
  users: ["admin"],
  setting: ["admin"],
  audit: ["admin"],
  password: ["admin", "operator"],
};

const view = document.getElementById("view");
let currentRoute = null;
let pollTimer = null;

function setConnection(state) {
  const el = document.getElementById("conn-indicator");
  el.className = "conn " + state;
  const text = { online: "online", offline: "offline", pending: "connecting…" }[state];
  document.getElementById("conn-text").textContent = text;
}

async function ensureSession() {
  if (Session.user) return Session.user;
  try {
    const res = await API.me();
    Session.setUser(res.user);
    Session.idleMinutes = res.idle_minutes || 0;
    return res.user;
  } catch (_) {
    return null;
  }
}

function canAccess(route, user) {
  return user && (ROLE_ACCESS[route] || []).includes(user.role);
}

// The first page a user sees after sign-in.
function homeRoute(user) {
  return user ? "dashboard" : "login";
}

function applyAuthUI(user) {
  document.body.classList.toggle("auth-none", !user);
  // A pending password change hides the navigation: that screen is all there is.
  document.body.classList.toggle("auth-pending", !!(user && user.must_change_password));
  // Show only the nav links for pages this user can open.
  document.querySelectorAll(".nav a[data-route]").forEach((link) => {
    link.style.display = canAccess(link.dataset.route, user) ? "" : "none";
  });

  const chip = document.getElementById("user-chip");
  if (user) {
    chip.hidden = false;
    const name = document.getElementById("user-name");
    const role = document.getElementById("user-role");
    const cls = { admin: "warn", operator: "info" }[user.role] || "dim";
    name.textContent = user.display_name || user.username;
    role.textContent = user.role;
    role.className = `chip ${cls}`;
  } else {
    chip.hidden = true;
  }
  currentRoute = null;
}

async function paint() {
  const hash = (location.hash.replace(/^#\/?/, "") || "home").split("?")[0];
  let user = await ensureSession();
  applyAuthUI(user);

  const route = (hash === "login" || hash === "home") && user ? homeRoute(user) : hash;
  let page;
  const showLogin = () => { currentRoute = Login; view.innerHTML = ""; const el = document.createElement("div"); view.appendChild(el); return Login.mount(el); };

  if (hash === "login" || !user) {
    // Signed out: stop any page's poll so it doesn't keep hitting 401.
    stopPoll();
    document.querySelectorAll(".nav a").forEach((a) => a.classList.remove("active"));
    if (currentRoute === Login) return;
    return showLogin();
  }

  if (user.must_change_password && route !== "password") {
    location.replace("#/password");
    return;
  }

  if (!canAccess(route, user)) {
    // The dashboard link (after login, Cancel) quietly goes to the user's home.
    if (route !== "dashboard" && ROUTES[route]) {
      UI.toast("You do not have access to that page.", "warn");
    }
    location.replace(`#/${homeRoute(user)}`);
    return;
  }

  page = ROUTES[route] || Dashboard;
  if (currentRoute === page) return;
  currentRoute = page;

  clearTimeout(pollTimer);

  document.querySelectorAll(".nav a").forEach((a) =>
    a.classList.toggle("active", a.dataset.route === (ROUTES[route] ? route : "dashboard"))
  );

  view.innerHTML = "";
  const pageEl = document.createElement("div");
  view.appendChild(pageEl);

  try {
    await page.mount(pageEl);
  } catch (err) {
    if (err.offline) setConnection("offline");
    else if (err.message && /401/.test(err.message)) setConnection("offline");
    // The user may have navigated away while this page was loading; a stale
    // failure must not replace the newer page.
    if (currentRoute !== page) return;
    pageEl.innerHTML = `
      <div class="card">
        <h2>Something went wrong</h2>
        <p class="subtext">${UI.escapeHtml(err.message || "Unknown error")}</p>
        <button class="btn btn-primary" id="pg-retry">Retry</button>
      </div>`;
    pageEl.querySelector("#pg-retry").onclick = () => location.reload();
  }
}

async function heartbeat() {
  try {
    await API.health();
    setConnection("online");
  } catch (_) {
    setConnection("offline");
  }
}

function logout() {
  API.logout().catch(() => {});
  Session.clear();
  window.dispatchEvent(new CustomEvent("auth:changed"));
  location.hash = "#/dashboard";
}

window.addEventListener("hashchange", () => {
  // A dialog belongs to the page that opened it.
  document.getElementById("modal-backdrop").hidden = true;
  const m = document.getElementById("modal");
  m.hidden = true;
  m.innerHTML = "";
  paint();
});
window.addEventListener("auth:changed", () => paint());
window.addEventListener("auth:expired", () => {
  UI.toast("Session expired, please sign in again.", "warn");
  paint();
});

window.addEventListener("DOMContentLoaded", () => {
  document.getElementById("btn-logout").onclick = logout;
  startIdleWatch((mins) => {
    logout();
    UI.toast(`Signed out after ${mins} minutes without activity.`, "warn", 10000);
  });
  heartbeat();
  setInterval(heartbeat, 10000);
  paint();
});

export function pollEvery(ms, fn) {
  const run = async () => { try { await fn(); } catch (_) {} };
  clearTimeout(pollTimer);
  pollTimer = setTimeout(run, ms);
}

export function stopPoll() {
  clearTimeout(pollTimer);
  pollTimer = null;
}

export { API, UI };