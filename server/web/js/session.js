// The session token is an HttpOnly cookie set by the server at login. Page
// scripts cannot read it and it is not kept in any storage, so only the signed-in
// user's profile is cached here. Whether a session exists is asked from the
// server (GET /api/auth/me).
const Session = {
  user: null,
  // Sign-out after this many minutes without input (0 = off). Sent by the
  // server with the login and "who am I" responses.
  idleMinutes: 0,

  setUser(u) { this.user = u || null; },

  clear() { this.setUser(null); this.idleMinutes = 0; },

  role() { return this.user ? this.user.role : null; },

  isAdmin() { return this.role() === "admin"; },
};

export default Session;
