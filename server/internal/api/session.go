package api

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/monarsh/snatchpark-vpn/server/internal/auth"
	"github.com/monarsh/snatchpark-vpn/server/internal/db"
)

// dummyHash makes a sign-in with an unknown username take as long as a real one.
var dummyHash, _ = auth.HashPassword("unused-password")

type sessionUser struct {
	ID                 int64   `json:"id"`
	Username           string  `json:"username"`
	DisplayName        string  `json:"display_name"`
	Email              string  `json:"email"`
	Notes              string  `json:"notes"`
	Role               string  `json:"role"`
	Active             bool    `json:"active"`
	MustChangePassword bool    `json:"must_change_password"`
	LastLogin          *string `json:"last_login"`
	CreatedAt          string  `json:"created_at"`
	tokenHash          string
}

const userCols = `id, username, display_name, email, notes, role, active, must_change_password, last_login, created_at`

func scanUser(row interface{ Scan(...any) error }) (*sessionUser, error) {
	var u sessionUser
	var last sql.NullString
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Notes, &u.Role, &u.Active, &u.MustChangePassword, &last, &u.CreatedAt); err != nil {
		return nil, err
	}
	if last.Valid {
		u.LastLogin = &last.String
	}
	return &u, nil
}

// SeedAdmin creates admin/admin (must change password) when there are no users.
func (s *Server) SeedAdmin() error {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	hash, err := auth.HashPassword("admin")
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO users(username, display_name, role, password_hash, must_change_password, created_at) VALUES('admin','Administrator','admin',?,1,?)`, hash, db.Now())
	if err == nil {
		log.Printf("created user admin with password admin: change it at the first sign-in")
	}
	return err
}

func (s *Server) sessionFromRequest(r *http.Request) *sessionUser {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	th := auth.HashToken(c.Value)
	row := s.db.QueryRow(`SELECT `+prefixCols("u.", userCols)+` FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND u.active=1`, th)
	u, err := scanUser(row)
	if err != nil {
		return nil
	}
	u.tokenHash = th
	return u
}

func prefixCols(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = p + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

// csrfOK requires the X-SP-Request header on state-changing calls. A
// cross-site form post cannot set it.
func csrfOK(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	return r.Header.Get("X-SP-Request") == "1"
}

// user wraps a handler that needs any signed-in user.
func (s *Server) user(h func(http.ResponseWriter, *http.Request, *sessionUser), allowPending bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !csrfOK(r) {
			writeErr(w, http.StatusForbidden, "Missing X-SP-Request header")
			return
		}
		u := s.sessionFromRequest(r)
		if u == nil {
			writeErr(w, http.StatusUnauthorized, "Not signed in")
			return
		}
		if u.MustChangePassword && !allowPending {
			writeErr(w, http.StatusForbidden, "Password change required")
			return
		}
		if r.Method != http.MethodGet {
			_, _ = s.db.Exec(`UPDATE sessions SET last_seen=? WHERE token_hash=?`, db.Now(), u.tokenHash)
		}
		h(w, r, u)
	}
}

// role wraps a handler that needs one of roles.
func (s *Server) role(h func(http.ResponseWriter, *http.Request, *sessionUser), roles ...string) http.HandlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, u *sessionUser) {
		for _, ro := range roles {
			if u.Role == ro {
				h(w, r, u)
				return
			}
		}
		writeErr(w, http.StatusForbidden, "Not allowed for role "+u.Role)
	}, false)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !csrfOK(r) {
		writeErr(w, http.StatusForbidden, "Missing X-SP-Request header")
		return
	}
	ip := clientIP(r)
	if !s.loginLimit.Allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "Too many sign-in attempts. Wait one minute.")
		return
	}
	var req struct{ Username, Password string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var hash string
	var id int64
	var active bool
	err := s.db.QueryRow(`SELECT id, password_hash, active FROM users WHERE username=?`, strings.TrimSpace(req.Username)).Scan(&id, &hash, &active)
	if err != nil || !active || !auth.CheckPassword(hash, req.Password) {
		if err != nil {
			auth.CheckPassword(dummyHash, req.Password) // same time as a real check
		}
		writeErr(w, http.StatusUnauthorized, "Wrong username or password")
		return
	}
	s.loginLimit.Reset(ip)
	token := auth.RandomToken(32)
	now := db.Now()
	if _, err := s.db.Exec(`INSERT INTO sessions(token_hash,user_id,created_at,last_seen) VALUES(?,?,?,?)`, auth.HashToken(token), id, now, now); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec(`UPDATE users SET last_login=? WHERE id=?`, now, id)
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteStrictMode,
	})
	u, _ := scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
	s.db.Audit(u.Username, "login", ip)
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "idle_minutes": s.cfg.IdleMinutes})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token_hash=?`, auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u := s.sessionFromRequest(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "Not signed in")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "idle_minutes": s.cfg.IdleMinutes, "version": Version})
}

func (s *Server) activity(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	writeJSON(w, http.StatusOK, map[string]any{"idle_minutes": s.cfg.IdleMinutes})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, u *sessionUser) {
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var hash string
	_ = s.db.QueryRow(`SELECT password_hash FROM users WHERE id=?`, u.ID).Scan(&hash)
	if !auth.CheckPassword(hash, req.Current) {
		writeErr(w, http.StatusBadRequest, "The current password is wrong.")
		return
	}
	if p := auth.PasswordProblem(req.New, u.Username); p != "" {
		writeErr(w, http.StatusBadRequest, p)
		return
	}
	if req.New == req.Current {
		writeErr(w, http.StatusBadRequest, "The new password must be different from the current one.")
		return
	}
	nh, _ := auth.HashPassword(req.New)
	_, _ = s.db.Exec(`UPDATE users SET password_hash=?, must_change_password=0 WHERE id=?`, nh, u.ID)
	// End the other sessions of this user.
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE user_id=? AND token_hash<>?`, u.ID, u.tokenHash)
	s.db.Audit(u.Username, "password.change", "")
	nu, _ := scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, u.ID))
	writeJSON(w, http.StatusOK, map[string]any{"user": nu})
}

// ---------- users (admin) ----------

func (s *Server) listUsers(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	rows, err := s.db.Query(`SELECT ` + userCols + ` FROM users ORDER BY username`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []*sessionUser{}
	for rows.Next() {
		if u, err := scanUser(rows); err == nil {
			out = append(out, u)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type userReq struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
	Email       string `json:"email"`
	Notes       string `json:"notes"`
	Role        string `json:"role"`
	Active      *bool  `json:"active"`
}

func validRole(r string) bool { return r == auth.RoleAdmin || r == auth.RoleOperator }

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	var req userReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || !validRole(req.Role) {
		writeErr(w, http.StatusBadRequest, "Username and a role (admin or operator) are required.")
		return
	}
	if p := auth.PasswordProblem(req.Password, req.Username); p != "" {
		writeErr(w, http.StatusBadRequest, p)
		return
	}
	hash, _ := auth.HashPassword(req.Password)
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	res, err := s.db.Exec(`INSERT INTO users(username,display_name,email,notes,role,password_hash,created_at) VALUES(?,?,?,?,?,?,?)`,
		req.Username, req.DisplayName, req.Email, req.Notes, req.Role, hash, db.Now())
	if err != nil {
		writeErr(w, http.StatusConflict, "That username already exists.")
		return
	}
	id, _ := res.LastInsertId()
	s.db.Audit(me.Username, "user.create", req.Username+" ("+req.Role+")")
	u, _ := scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) adminCount(exceptID int64) int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin' AND active=1 AND id<>?`, exceptID).Scan(&n)
	return n
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	cur, err := scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
	if err != nil {
		writeErr(w, http.StatusNotFound, "User not found")
		return
	}
	var req userReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Username = strings.TrimSpace(req.Username); req.Username == "" {
		req.Username = cur.Username
	}
	if req.Role == "" {
		req.Role = cur.Role
	}
	if !validRole(req.Role) {
		writeErr(w, http.StatusBadRequest, "Role must be admin or operator.")
		return
	}
	active := cur.Active
	if req.Active != nil {
		active = *req.Active
	}
	if cur.Role == auth.RoleAdmin && (req.Role != auth.RoleAdmin || !active) && s.adminCount(id) == 0 {
		writeErr(w, http.StatusBadRequest, "Keep at least one active admin.")
		return
	}
	_, err = s.db.Exec(`UPDATE users SET username=?, display_name=?, email=?, notes=?, role=?, active=? WHERE id=?`,
		req.Username, req.DisplayName, req.Email, req.Notes, req.Role, active, id)
	if err != nil {
		writeErr(w, http.StatusConflict, "That username already exists.")
		return
	}
	if !active {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE user_id=?`, id)
	}
	s.db.Audit(me.Username, "user.update", req.Username)
	u, _ := scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) setUserPassword(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	cur, err := scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
	if err != nil {
		writeErr(w, http.StatusNotFound, "User not found")
		return
	}
	var req struct{ Password string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if p := auth.PasswordProblem(req.Password, cur.Username); p != "" {
		writeErr(w, http.StatusBadRequest, p)
		return
	}
	h, _ := auth.HashPassword(req.Password)
	_, _ = s.db.Exec(`UPDATE users SET password_hash=? WHERE id=?`, h, id)
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE user_id=?`, id)
	s.db.Audit(me.Username, "user.password", cur.Username)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	if id == me.ID {
		writeErr(w, http.StatusBadRequest, "You cannot delete yourself.")
		return
	}
	cur, err := scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) || cur == nil {
		writeErr(w, http.StatusNotFound, "User not found")
		return
	}
	if cur.Role == auth.RoleAdmin && s.adminCount(id) == 0 {
		writeErr(w, http.StatusBadRequest, "Keep at least one active admin.")
		return
	}
	_, _ = s.db.Exec(`DELETE FROM users WHERE id=?`, id)
	s.db.Audit(me.Username, "user.delete", cur.Username)
	w.WriteHeader(http.StatusNoContent)
}
