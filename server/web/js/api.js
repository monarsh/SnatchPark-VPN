import Session from "./session.js";

const API = (() => {
  // The folder this page was loaded from, without the trailing slash: "" when
  // the UI is served at the domain root, "/vpn" behind a proxy path.
  const BASE = new URL(".", window.location.href).pathname.replace(/\/$/, "");
  const url = (path) => (path && path.startsWith("/") ? BASE + path : path);

  async function request(method, path, body) {
    // The session cookie is sent automatically. X-SP-Request lets the server tell
    // this page's calls apart from a cross-site form post.
    const opts = { method, headers: { "X-SP-Request": "1" } };
    if (body) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    let res;
    try {
      res = await fetch(url(path), opts);
    } catch (err) {
      throw Object.assign(new Error("Server not reachable"), { offline: true, cause: err });
    }
    const authCall = path.startsWith("/api/auth/login") || path.startsWith("/api/auth/logout")
      || path.startsWith("/api/auth/me");
    if (res.status === 401 && !authCall) {
      Session.clear();
      window.dispatchEvent(new CustomEvent("auth:expired"));
    }
    // The account must choose a new password first (for example the seeded
    // admin/admin). Send the UI to that screen.
    if (res.status === 403 && Session.user && !Session.user.must_change_password) {
      const j = await res.clone().json().catch(() => null);
      if (j && j.error === "Password change required") {
        Session.setUser({ ...Session.user, must_change_password: true });
        window.dispatchEvent(new CustomEvent("auth:changed"));
      }
    }
    const type = res.headers.get("Content-Type") || "";
    if (res.status !== 204 && !type.includes("application/json") && (res.ok || res.redirected)) {
      throw new Error(`${res.status}: The server sent a web page instead of data for ${path}. `
        + "Check that the latest version is deployed and the web address is right, then reload.");
    }
    if (!res.ok) {
      let detail = res.statusText;
      try {
        const j = await res.json();
        if (j && j.error) detail = j.error;
      } catch (_) { /* keep statusText */ }
      throw new Error(`${res.status}: ${detail}`);
    }
    if (res.status === 204) return null;
    return res.json();
  }

  const api = {
    get: (p) => request("GET", p),
    post: (p, b) => request("POST", p, b),
    put: (p, b) => request("PUT", p, b),
    del: (p) => request("DELETE", p),
  };

  return {
    url,
    dashboard: () => api.get("/api/dashboard"),
    health: () => api.get("/api/health"),

    peers: () => api.get("/api/peers"),
    updatePeer: (id, b) => api.put(`/api/peers/${id}`, b),
    deletePeer: (id) => api.del(`/api/peers/${id}`),

    sites: () => api.get("/api/sites"),
    createSite: (b) => api.post("/api/sites", b),
    updateSite: (id, b) => api.put(`/api/sites/${id}`, b),
    deleteSite: (id) => api.del(`/api/sites/${id}`),

    subnets: () => api.get("/api/subnets"),
    createSubnet: (b) => api.post("/api/subnets", b),
    updateSubnet: (id, b) => api.put(`/api/subnets/${id}`, b),
    deleteSubnet: (id) => api.del(`/api/subnets/${id}`),

    groups: () => api.get("/api/groups"),
    createGroup: (b) => api.post("/api/groups", b),
    updateGroup: (id, b) => api.put(`/api/groups/${id}`, b),
    deleteGroup: (id) => api.del(`/api/groups/${id}`),

    rules: () => api.get("/api/rules"),
    createRule: (b) => api.post("/api/rules", b),
    updateRule: (id, b) => api.put(`/api/rules/${id}`, b),
    deleteRule: (id) => api.del(`/api/rules/${id}`),
    matrix: () => api.get("/api/matrix"),

    authKeys: () => api.get("/api/authkeys"),
    createAuthKey: (b) => api.post("/api/authkeys", b),
    revokeAuthKey: (id) => api.del(`/api/authkeys/${id}`),

    audit: () => api.get("/api/audit"),
    settings: () => api.get("/api/settings"),

    login: (b) => api.post("/api/auth/login", b),
    logout: () => api.post("/api/auth/logout"),
    me: () => api.get("/api/auth/me"),
    changePassword: (b) => api.post("/api/auth/password", b),
    activity: () => api.post("/api/auth/activity"),

    users: () => api.get("/api/users"),
    createUser: (b) => api.post("/api/users", b),
    updateUser: (id, b) => api.put(`/api/users/${id}`, b),
    setUserPassword: (id, b) => api.post(`/api/users/${id}/password`, b),
    deleteUser: (id) => api.del(`/api/users/${id}`),
  };
})();

export default API;
