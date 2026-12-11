package api

import (
	"database/sql"
	"encoding/base64"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/monarsh/snatchpark-vpn/pkg/proto"
	"github.com/monarsh/snatchpark-vpn/server/internal/auth"
	"github.com/monarsh/snatchpark-vpn/server/internal/db"
	"github.com/monarsh/snatchpark-vpn/server/internal/ipam"
)

const pollWait = 25 * time.Second

func validKey(k string) bool {
	b, err := base64.StdEncoding.DecodeString(k)
	return err == nil && len(b) == 32
}

func netJoin(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// stunHost is the host peers use for STUN/TURN.
func (s *Server) stunHost(r *http.Request) string {
	if s.cfg.PublicHost != "" {
		return s.cfg.PublicHost
	}
	if s.cfg.TURNPublicIP != "" {
		return s.cfg.TURNPublicIP
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var req proto.RegisterRequest
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !validKey(req.NodeKey) || !validKey(req.DiscoKey) {
		writeErr(w, http.StatusBadRequest, "node_key and disco_key must be 32-byte base64 keys")
		return
	}
	if !s.loginLimit.Allow("register:" + clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "Too many attempts. Wait one minute.")
		return
	}
	var keyID int64
	var reusable, preApproved, revoked bool
	var used int
	var expires sql.NullString
	var tags string
	err := s.db.QueryRow(`SELECT id, reusable, pre_approved, used_count, expires_at, revoked, tags FROM authkeys WHERE key_hash=?`,
		auth.HashToken(strings.TrimSpace(req.AuthKey))).Scan(&keyID, &reusable, &preApproved, &used, &expires, &revoked, &tags)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "Unknown auth key")
		return
	}
	if revoked {
		writeErr(w, http.StatusUnauthorized, "Auth key is revoked")
		return
	}
	if expires.Valid {
		if t, err := time.Parse(time.RFC3339, expires.String); err == nil && time.Now().After(t) {
			writeErr(w, http.StatusUnauthorized, "Auth key has expired")
			return
		}
	}
	if !reusable && used > 0 {
		writeErr(w, http.StatusUnauthorized, "Auth key was already used")
		return
	}
	s.loginLimit.Reset("register:" + clientIP(r))

	token := auth.RandomToken(32)
	approved := preApproved || s.cfg.AutoApprove
	name := sanitizeName(req.Hostname)
	var peerID int64
	// The same node key enrolls again: keep the peer and its address.
	err = s.db.QueryRow(`SELECT id FROM peers WHERE node_key=?`, req.NodeKey).Scan(&peerID)
	if err == nil {
		_, err = s.db.Exec(`UPDATE peers SET token_hash=?, disco_key=?, hostname=?, os=?, client_version=?, approved=MAX(approved,?) WHERE id=?`,
			auth.HashToken(token), req.DiscoKey, req.Hostname, req.OS, req.Version, approved, peerID)
	} else {
		var ip netip.Addr
		ip, err = s.nextOverlayIP()
		if err == nil {
			var res sql.Result
			res, err = s.db.Exec(`INSERT INTO peers(name, hostname, os, client_version, node_key, disco_key, token_hash, overlay_ip, tags, approved, created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
				name, req.Hostname, req.OS, req.Version, req.NodeKey, req.DiscoKey, auth.HashToken(token), ip.String(), tags, approved, db.Now())
			if err == nil {
				peerID, _ = res.LastInsertId()
			}
		}
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec(`UPDATE authkeys SET used_count=used_count+1 WHERE id=?`, keyID)
	s.db.Audit("peer:"+name, "peer.register", req.OS+" "+clientIP(r))
	s.bump()
	writeJSON(w, http.StatusOK, proto.RegisterResponse{PeerID: peerID, NodeToken: token, Approved: approved})
}

func sanitizeName(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	var b strings.Builder
	for _, c := range h {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			b.WriteRune(c)
		} else if c == '.' || c == '_' || c == ' ' {
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "peer"
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

func (s *Server) nextOverlayIP() (netip.Addr, error) {
	rows, err := s.db.Query(`SELECT overlay_ip FROM peers`)
	if err != nil {
		return netip.Addr{}, err
	}
	defer rows.Close()
	used := map[netip.Addr]bool{}
	for rows.Next() {
		var ip string
		if rows.Scan(&ip) == nil {
			if a, err := netip.ParseAddr(ip); err == nil {
				used[a] = true
			}
		}
	}
	return ipam.AllocOverlay(s.cfg.Overlay(), used)
}

func (s *Server) peerFromToken(r *http.Request) *peerRow {
	h := r.Header.Get("Authorization")
	tok, ok := strings.CutPrefix(h, "Bearer ")
	if !ok || tok == "" {
		return nil
	}
	p, err := scanPeer(s.db.QueryRow(`SELECT `+peerCols+` FROM peers WHERE token_hash=?`, auth.HashToken(tok)))
	if err != nil {
		return nil
	}
	return p
}

func validEndpoints(in []string) []string {
	out := []string{}
	for _, e := range in {
		ap, err := netip.ParseAddrPort(e)
		if err != nil || ap.Port() == 0 || ap.Addr().Zone() != "" {
			continue
		}
		// IPv4, or global/unique-local IPv6 (no link-local, no zone).
		if a := ap.Addr(); a.Is4() || (a.Is6() && !a.Is4In6() && a.IsGlobalUnicast()) {
			out = append(out, ap.String())
		}
		if len(out) >= 16 {
			break
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (s *Server) poll(w http.ResponseWriter, r *http.Request) {
	p := s.peerFromToken(r)
	if p == nil {
		writeErr(w, http.StatusUnauthorized, "Unknown node token: enroll again")
		return
	}
	var req proto.PollRequest
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	eps := validEndpoints(req.Endpoints)
	relayAddr := ""
	if ap, err := netip.ParseAddrPort(req.RelayAddr); err == nil {
		relayAddr = ap.String()
	}
	changed := !slices.Equal(eps, p.Endpoints) || relayAddr != p.RelayAddr ||
		(req.DiscoKey != "" && req.DiscoKey != p.DiscoKey)
	discoKey := p.DiscoKey
	if req.DiscoKey != "" && validKey(req.DiscoKey) {
		discoKey = req.DiscoKey
	}
	_, _ = s.db.Exec(`UPDATE peers SET endpoints=?, relay_addr=?, disco_key=?, paths=?, lan_addrs=?, last_seen=?, client_version=COALESCE(NULLIF(?,''),client_version), os=COALESCE(NULLIF(?,''),os) WHERE id=?`,
		db.JSON(eps), relayAddr, discoKey, db.JSON(req.Paths), db.JSON(req.LANAddrs), db.Now(), req.ClientVer, req.OS, p.ID)

	s.mu.Lock()
	wasOnline := false
	if t, ok := s.online[p.ID]; ok && time.Since(t) < 70*time.Second {
		wasOnline = true
	}
	s.online[p.ID] = time.Now()
	s.mu.Unlock()
	if changed || !wasOnline {
		s.bump()
	}

	deadline := time.NewTimer(pollWait)
	defer deadline.Stop()
	for {
		st, err := s.currentState()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.mu.Lock()
		punch := s.punch[p.ID]
		delete(s.punch, p.ID)
		ch := s.changed
		s.mu.Unlock()
		if st.version != req.Version || len(punch) > 0 {
			nm := s.buildNetmap(st, p.ID, s.stunHost(r))
			nm.Punch = punch
			writeJSON(w, http.StatusOK, nm)
			return
		}
		select {
		case <-ch:
		case <-deadline.C:
			nm := s.buildNetmap(st, p.ID, s.stunHost(r))
			writeJSON(w, http.StatusOK, nm)
			return
		case <-r.Context().Done():
			return
		}
		s.mu.Lock()
		s.online[p.ID] = time.Now()
		s.mu.Unlock()
	}
}

// callMeMaybe asks another peer to ping this one now (hole punching).
func (s *Server) callMeMaybe(w http.ResponseWriter, r *http.Request) {
	p := s.peerFromToken(r)
	if p == nil {
		writeErr(w, http.StatusUnauthorized, "Unknown node token")
		return
	}
	var req proto.CallMeMaybe
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	st, err := s.currentState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Only between peers that may talk.
	if v := st.views[p.ID]; v == nil || !v.Peers[req.PeerID] {
		writeErr(w, http.StatusForbidden, "Not allowed")
		return
	}
	s.mu.Lock()
	if !slices.Contains(s.punch[req.PeerID], p.ID) {
		s.punch[req.PeerID] = append(s.punch[req.PeerID], p.ID)
	}
	old := s.changed
	s.changed = make(chan struct{})
	close(old) // wake the polls without a new version
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
