// Sign-out after inactivity. Mouse, keyboard and touch count as activity;
// background polling does not. The last input time is shared between tabs
// (localStorage), so a busy tab keeps the others signed in; the tabs share one
// session cookie anyway. Input is reported to the server at most about once a
// minute, and the server ends sessions idle for the limit plus 2 minutes, which
// covers tabs that were closed.
import API from "./api.js";
import UI from "./ui.js";
import Session from "./session.js";

const KEY = "sp_last_input";
const WARN_MS = 60 * 1000;
const REPORT_MS = 60 * 1000;

let last = Date.now();
let reported = 0;
let warning = null;
let storeTimer = null;

function sharedLastInput() {
  try { return Math.max(last, Number(localStorage.getItem(KEY)) || 0); } catch (_) { return last; }
}

function dismissWarning() {
  if (warning) { warning.remove(); warning = null; }
}

function noteInput() {
  last = Date.now();
  dismissWarning();
  if (!storeTimer) {
    storeTimer = setTimeout(() => {
      storeTimer = null;
      try { localStorage.setItem(KEY, String(last)); } catch (_) { /* storage blocked */ }
    }, 1000);
  }
}

export function startIdleWatch(signOut) {
  for (const ev of ["mousemove", "mousedown", "keydown", "touchstart", "wheel"]) {
    window.addEventListener(ev, noteInput, { passive: true, capture: true });
  }
  // Input in another tab cancels this tab's warning.
  window.addEventListener("storage", (e) => { if (e.key === KEY) dismissWarning(); });

  setInterval(() => {
    const mins = Session.idleMinutes;
    if (!Session.user || !mins) { dismissWarning(); return; }
    const lastInput = sharedLastInput();
    const quiet = Date.now() - lastInput;
    if (quiet >= mins * 60000) {
      dismissWarning();
      signOut(mins);
    } else if (quiet >= mins * 60000 - WARN_MS) {
      if (!warning) {
        warning = UI.toast("No activity detected. You will be signed out in 1 minute. "
          + "Move the mouse or press a key to stay signed in.", "warn", WARN_MS + 10000);
      }
    } else if (lastInput > reported + REPORT_MS) {
      reported = Date.now();
      API.activity().then((r) => {
        if (r && typeof r.idle_minutes === "number") Session.idleMinutes = r.idle_minutes;
      }).catch(() => {});
    }
  }, 5000);
}
