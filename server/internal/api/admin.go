package api

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/monarsh/snatchpark-vpn/pkg/proto"
	"github.com/monarsh/snatchpark-vpn/server/internal/auth"
	"github.com/monarsh/snatchpark-vpn/server/internal/db"
	"github.com/monarsh/snatchpark-vpn/server/internal/ipam"
	"github.com/monarsh/snatchpark-vpn/server/internal/policy"
)

// ---------- dashboard ----------

func (s *Server) dashboard(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	st, err := s.currentState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var total, online, pending, routers, direct, relayed int
	for _, p := range st.peers {
		total++
		if !p.Approved {
			pending++
		}
		if p.SiteID > 0 {
			routers++
		}
		if s.isOnline(p.ID) {
			online++
			for _, ps := range p.Paths {
				switch ps.Path {
				case "direct":
					direct++
				case "relay":
					relayed++
				}
			}
		}
	}
	allocs := 0
	if s.relay != nil {
		allocs = s.relay.Allocations()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"peers":   map[string]int{"total": total, "online": online, "pending": pending, "routers": routers},
		"paths":   map[string]int{"direct": direct, "relay": relayed},
		"sites":   len(st.model.Sites),
		"subnets": len(st.model.Subnets),
		"rules":   len(st.model.Rules),
		"relay":   map[string]any{"allocations": allocs, "enabled": s.relay != nil && s.cfg.TURNEnabled},
		"version": Version,
	})
}

// ---------- peers ----------

func (s *Server) listPeers(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	st, err := s.currentState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	peers, err := s.loadPeers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []*peerRow{}
	for _, p := range peers {
		p.Online = s.isOnline(p.ID)
		p.SiteName = st.sites[p.SiteID]
		if p.Paths == nil {
			p.Paths = []proto.PathStat{}
		}
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updatePeer(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	cur, err := scanPeer(s.db.QueryRow(`SELECT `+peerCols+` FROM peers WHERE id=?`, id))
	if err != nil {
		writeErr(w, http.StatusNotFound, "Peer not found")
		return
	}
	var req struct {
		Name     *string   `json:"name"`
		Tags     *[]string `json:"tags"`
		SiteID   *int64    `json:"site_id"`
		Approved *bool     `json:"approved"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name, tags, site, approved := cur.Name, cur.Tags, cur.SiteID, cur.Approved
	if req.Name != nil {
		name = sanitizeName(*req.Name)
	}
	if req.Tags != nil {
		tags = []string{}
		for _, t := range *req.Tags {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, sanitizeName(t))
			}
		}
	}
	if req.SiteID != nil {
		site = *req.SiteID
		if site != 0 {
			var n int
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM sites WHERE id=?`, site).Scan(&n)
			if n == 0 {
				writeErr(w, http.StatusBadRequest, "Site not found")
				return
			}
		}
		if site != cur.SiteID {
			// Subnets of the old site lose this router.
			_, _ = s.db.Exec(`UPDATE subnets SET router_peer_id=NULL WHERE router_peer_id=? AND site_id<>?`, id, site)
		}
	}
	if req.Approved != nil {
		approved = *req.Approved
	}
	_, err = s.db.Exec(`UPDATE peers SET name=?, tags=?, site_id=?, approved=? WHERE id=?`, name, db.JSON(tags), db.NullID(site), approved, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.db.Audit(me.Username, "peer.update", fmt.Sprintf("%s approved=%v site=%d tags=%v", name, approved, site, tags))
	s.bump()
	p, _ := scanPeer(s.db.QueryRow(`SELECT `+peerCols+` FROM peers WHERE id=?`, id))
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) deletePeer(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var name string
	if err := s.db.QueryRow(`SELECT name FROM peers WHERE id=?`, id).Scan(&name); err != nil {
		writeErr(w, http.StatusNotFound, "Peer not found")
		return
	}
	_, _ = s.db.Exec(`DELETE FROM peers WHERE id=?`, id)
	s.removeFromGroups(id)
	s.removeSelector(fmt.Sprintf("peer:%d", id))
	s.db.Audit(me.Username, "peer.delete", name)
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeFromGroups(peerID int64) {
	rows, err := s.db.Query(`SELECT id, members FROM groups_`)
	if err != nil {
		return
	}
	type g struct {
		id int64
		m  []int64
	}
	var gs []g
	for rows.Next() {
		var x g
		var m string
		if rows.Scan(&x.id, &m) == nil {
			x.m = db.FromJSON[[]int64](m)
			gs = append(gs, x)
		}
	}
	rows.Close()
	for _, x := range gs {
		var keep []int64
		for _, m := range x.m {
			if m != peerID {
				keep = append(keep, m)
			}
		}
		if len(keep) != len(x.m) {
			_, _ = s.db.Exec(`UPDATE groups_ SET members=? WHERE id=?`, db.JSON(keep), x.id)
		}
	}
}

// removeSelector drops a selector from every rule; rules left empty are deleted.
func (s *Server) removeSelector(sel string) {
	rows, err := s.db.Query(`SELECT id, src, dst FROM rules`)
	if err != nil {
		return
	}
	type r struct {
		id       int64
		src, dst []string
	}
	var rs []r
	for rows.Next() {
		var x r
		var a, b string
		if rows.Scan(&x.id, &a, &b) == nil {
			x.src = db.FromJSON[[]string](a)
			x.dst = db.FromJSON[[]string](b)
			rs = append(rs, x)
		}
	}
	rows.Close()
	drop := func(in []string) []string {
		var out []string
		for _, v := range in {
			if v != sel {
				out = append(out, v)
			}
		}
		return out
	}
	for _, x := range rs {
		ns, nd := drop(x.src), drop(x.dst)
		if len(ns) == len(x.src) && len(nd) == len(x.dst) {
			continue
		}
		if len(ns) == 0 || len(nd) == 0 {
			_, _ = s.db.Exec(`DELETE FROM rules WHERE id=?`, x.id)
		} else {
			_, _ = s.db.Exec(`UPDATE rules SET src=?, dst=? WHERE id=?`, db.JSON(ns), db.JSON(nd), x.id)
		}
	}
}

// ---------- sites ----------

type siteRow struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IntraSite   bool   `json:"intra_site"`
	SNAT        bool   `json:"snat"`
	CreatedAt   string `json:"created_at"`
	Subnets     int    `json:"subnets"`
	Routers     int    `json:"routers"`
}

func (s *Server) listSites(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	rows, err := s.db.Query(`SELECT s.id, s.name, s.description, s.intra_site, s.snat, s.created_at,
		(SELECT COUNT(*) FROM subnets n WHERE n.site_id=s.id), (SELECT COUNT(*) FROM peers p WHERE p.site_id=s.id)
		FROM sites s ORDER BY s.name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []siteRow{}
	for rows.Next() {
		var x siteRow
		if rows.Scan(&x.ID, &x.Name, &x.Description, &x.IntraSite, &x.SNAT, &x.CreatedAt, &x.Subnets, &x.Routers) == nil {
			out = append(out, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type siteReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	IntraSite   *bool  `json:"intra_site"`
	SNAT        *bool  `json:"snat"`
}

func boolOr(p *bool, d bool) bool {
	if p == nil {
		return d
	}
	return *p
}

func (s *Server) createSite(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	var req siteReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name = strings.TrimSpace(req.Name); req.Name == "" {
		writeErr(w, http.StatusBadRequest, "Name is required.")
		return
	}
	res, err := s.db.Exec(`INSERT INTO sites(name, description, intra_site, snat, created_at) VALUES(?,?,?,?,?)`,
		req.Name, req.Description, boolOr(req.IntraSite, true), boolOr(req.SNAT, true), db.Now())
	if err != nil {
		writeErr(w, http.StatusConflict, "A site with that name already exists.")
		return
	}
	id, _ := res.LastInsertId()
	s.db.Audit(me.Username, "site.create", req.Name)
	s.bump()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) updateSite(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var cur siteRow
	if err := s.db.QueryRow(`SELECT name, description, intra_site, snat FROM sites WHERE id=?`, id).Scan(&cur.Name, &cur.Description, &cur.IntraSite, &cur.SNAT); err != nil {
		writeErr(w, http.StatusNotFound, "Site not found")
		return
	}
	var req siteReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name = strings.TrimSpace(req.Name); req.Name == "" {
		req.Name = cur.Name
	}
	_, err := s.db.Exec(`UPDATE sites SET name=?, description=?, intra_site=?, snat=? WHERE id=?`,
		req.Name, req.Description, boolOr(req.IntraSite, cur.IntraSite), boolOr(req.SNAT, cur.SNAT), id)
	if err != nil {
		writeErr(w, http.StatusConflict, "A site with that name already exists.")
		return
	}
	s.db.Audit(me.Username, "site.update", req.Name)
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteSite(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var name string
	if err := s.db.QueryRow(`SELECT name FROM sites WHERE id=?`, id).Scan(&name); err != nil {
		writeErr(w, http.StatusNotFound, "Site not found")
		return
	}
	var subIDs []int64
	rows, _ := s.db.Query(`SELECT id FROM subnets WHERE site_id=?`, id)
	if rows != nil {
		for rows.Next() {
			var x int64
			if rows.Scan(&x) == nil {
				subIDs = append(subIDs, x)
			}
		}
		rows.Close()
	}
	_, _ = s.db.Exec(`DELETE FROM sites WHERE id=?`, id)
	s.removeSelector(fmt.Sprintf("site:%d", id))
	for _, x := range subIDs {
		s.removeSelector(fmt.Sprintf("subnet:%d", x))
	}
	s.db.Audit(me.Username, "site.delete", name)
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

// ---------- subnets ----------

type subnetRow struct {
	ID         int64  `json:"id"`
	SiteID     int64  `json:"site_id"`
	SiteName   string `json:"site_name"`
	Name       string `json:"name"`
	RealCIDR   string `json:"real_cidr"`
	MappedCIDR string `json:"mapped_cidr"`
	RouterID   int64  `json:"router_peer_id"`
	RouterName string `json:"router_name"`
	CreatedAt  string `json:"created_at"`
}

func (s *Server) loadSubnets() ([]subnetRow, error) {
	rows, err := s.db.Query(`SELECT n.id, n.site_id, s.name, n.name, n.real_cidr, n.mapped_cidr, COALESCE(n.router_peer_id,0), COALESCE(p.name,''), n.created_at
		FROM subnets n JOIN sites s ON s.id=n.site_id LEFT JOIN peers p ON p.id=n.router_peer_id ORDER BY s.name, n.real_cidr`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []subnetRow{}
	for rows.Next() {
		var x subnetRow
		if rows.Scan(&x.ID, &x.SiteID, &x.SiteName, &x.Name, &x.RealCIDR, &x.MappedCIDR, &x.RouterID, &x.RouterName, &x.CreatedAt) == nil {
			out = append(out, x)
		}
	}
	return out, rows.Err()
}

func (s *Server) listSubnets(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	out, err := s.loadSubnets()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type subnetReq struct {
	SiteID     int64  `json:"site_id"`
	Name       string `json:"name"`
	RealCIDR   string `json:"real_cidr"`
	MappedCIDR string `json:"mapped_cidr"`
	RouterID   int64  `json:"router_peer_id"`
}

// checkSubnet validates a subnet and returns the real and mapped prefixes.
func (s *Server) checkSubnet(req *subnetReq, selfID int64) (netip.Prefix, netip.Prefix, error) {
	var siteN int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM sites WHERE id=?`, req.SiteID).Scan(&siteN)
	if siteN == 0 {
		return netip.Prefix{}, netip.Prefix{}, fmt.Errorf("site not found")
	}
	real, err := netip.ParsePrefix(strings.TrimSpace(req.RealCIDR))
	if err != nil || !real.Addr().Is4() {
		return real, netip.Prefix{}, fmt.Errorf("real CIDR must be an IPv4 network, for example 10.0.0.0/8")
	}
	if real.Masked() != real {
		return real, netip.Prefix{}, fmt.Errorf("real CIDR %s is not a network address (use %s)", real, real.Masked())
	}
	if real.Overlaps(s.cfg.Overlay()) {
		return real, netip.Prefix{}, fmt.Errorf("real CIDR %s overlaps the overlay range %s", real, s.cfg.Overlay())
	}
	all, err := s.loadSubnets()
	if err != nil {
		return real, netip.Prefix{}, err
	}
	used := []netip.Prefix{s.cfg.Overlay()}
	for _, x := range all {
		if x.ID == selfID {
			continue
		}
		if m, err := netip.ParsePrefix(x.MappedCIDR); err == nil {
			used = append(used, m)
		}
		// Real ranges may repeat between sites, never inside one site.
		if rp, err := netip.ParsePrefix(x.RealCIDR); err == nil && x.SiteID == req.SiteID && rp.Overlaps(real) {
			return real, netip.Prefix{}, fmt.Errorf("real CIDR %s overlaps %s in the same site", real, rp)
		}
	}
	var mapped netip.Prefix
	if strings.TrimSpace(req.MappedCIDR) == "" {
		mapped, err = ipam.AllocMapped(real, s.cfg.Pools(), used)
		if err != nil {
			return real, mapped, err
		}
	} else {
		mapped, err = netip.ParsePrefix(strings.TrimSpace(req.MappedCIDR))
		if err != nil || !mapped.Addr().Is4() {
			return real, mapped, fmt.Errorf("mapped CIDR must be an IPv4 network")
		}
		if err := ipam.ValidateMapped(real, mapped, used); err != nil {
			return real, mapped, err
		}
	}
	if req.RouterID != 0 {
		var siteID sql.NullInt64
		if err := s.db.QueryRow(`SELECT site_id FROM peers WHERE id=?`, req.RouterID).Scan(&siteID); err != nil {
			return real, mapped, fmt.Errorf("router peer not found")
		}
		if siteID.Valid && siteID.Int64 != req.SiteID {
			return real, mapped, fmt.Errorf("that peer is a router of another site")
		}
	}
	return real, mapped, nil
}

func (s *Server) createSubnet(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	var req subnetReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	real, mapped, err := s.checkSubnet(&req, 0)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.db.Exec(`INSERT INTO subnets(site_id, name, real_cidr, mapped_cidr, router_peer_id, created_at) VALUES(?,?,?,?,?,?)`,
		req.SiteID, strings.TrimSpace(req.Name), real.String(), mapped.String(), db.NullID(req.RouterID), db.Now())
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if req.RouterID != 0 {
		_, _ = s.db.Exec(`UPDATE peers SET site_id=? WHERE id=?`, req.SiteID, req.RouterID)
	}
	id, _ := res.LastInsertId()
	s.db.Audit(me.Username, "subnet.create", fmt.Sprintf("%s -> %s", real, mapped))
	s.bump()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "real_cidr": real.String(), "mapped_cidr": mapped.String()})
}

func (s *Server) updateSubnet(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var siteID int64
	if err := s.db.QueryRow(`SELECT site_id FROM subnets WHERE id=?`, id).Scan(&siteID); err != nil {
		writeErr(w, http.StatusNotFound, "Subnet not found")
		return
	}
	var req subnetReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.SiteID == 0 {
		req.SiteID = siteID
	}
	real, mapped, err := s.checkSubnet(&req, id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, err = s.db.Exec(`UPDATE subnets SET site_id=?, name=?, real_cidr=?, mapped_cidr=?, router_peer_id=? WHERE id=?`,
		req.SiteID, strings.TrimSpace(req.Name), real.String(), mapped.String(), db.NullID(req.RouterID), id)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if req.RouterID != 0 {
		_, _ = s.db.Exec(`UPDATE peers SET site_id=? WHERE id=?`, req.SiteID, req.RouterID)
	}
	s.db.Audit(me.Username, "subnet.update", fmt.Sprintf("%s -> %s", real, mapped))
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteSubnet(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var real string
	if err := s.db.QueryRow(`SELECT real_cidr FROM subnets WHERE id=?`, id).Scan(&real); err != nil {
		writeErr(w, http.StatusNotFound, "Subnet not found")
		return
	}
	_, _ = s.db.Exec(`DELETE FROM subnets WHERE id=?`, id)
	s.removeSelector(fmt.Sprintf("subnet:%d", id))
	s.db.Audit(me.Username, "subnet.delete", real)
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

// ---------- groups ----------

type groupRow struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Members   []int64 `json:"members"`
	CreatedAt string  `json:"created_at"`
}

func (s *Server) listGroups(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	rows, err := s.db.Query(`SELECT id, name, members, created_at FROM groups_ ORDER BY name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []groupRow{}
	for rows.Next() {
		var x groupRow
		var m string
		if rows.Scan(&x.ID, &x.Name, &m, &x.CreatedAt) == nil {
			x.Members = db.FromJSON[[]int64](m)
			if x.Members == nil {
				x.Members = []int64{}
			}
			out = append(out, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	var req groupRow
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name = strings.TrimSpace(req.Name); req.Name == "" {
		writeErr(w, http.StatusBadRequest, "Name is required.")
		return
	}
	res, err := s.db.Exec(`INSERT INTO groups_(name, members, created_at) VALUES(?,?,?)`, req.Name, db.JSON(req.Members), db.Now())
	if err != nil {
		writeErr(w, http.StatusConflict, "A group with that name already exists.")
		return
	}
	id, _ := res.LastInsertId()
	s.db.Audit(me.Username, "group.create", req.Name)
	s.bump()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var req groupRow
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name = strings.TrimSpace(req.Name); req.Name == "" {
		writeErr(w, http.StatusBadRequest, "Name is required.")
		return
	}
	res, err := s.db.Exec(`UPDATE groups_ SET name=?, members=? WHERE id=?`, req.Name, db.JSON(req.Members), id)
	if err != nil {
		writeErr(w, http.StatusConflict, "A group with that name already exists.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "Group not found")
		return
	}
	s.db.Audit(me.Username, "group.update", req.Name)
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var name string
	if err := s.db.QueryRow(`SELECT name FROM groups_ WHERE id=?`, id).Scan(&name); err != nil {
		writeErr(w, http.StatusNotFound, "Group not found")
		return
	}
	_, _ = s.db.Exec(`DELETE FROM groups_ WHERE id=?`, id)
	s.removeSelector(fmt.Sprintf("group:%d", id))
	s.db.Audit(me.Username, "group.delete", name)
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

// ---------- rules ----------

type ruleRow struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	Src       []string          `json:"src"`
	Dst       []string          `json:"dst"`
	Proto     string            `json:"proto"`
	Ports     []proto.PortRange `json:"ports"`
	Enabled   bool              `json:"enabled"`
	CreatedAt string            `json:"created_at"`
}

func (s *Server) listRules(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	rows, err := s.db.Query(`SELECT id, name, src, dst, proto, ports, enabled, created_at FROM rules ORDER BY id`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []ruleRow{}
	for rows.Next() {
		var x ruleRow
		var src, dst, ports string
		if rows.Scan(&x.ID, &x.Name, &src, &dst, &x.Proto, &ports, &x.Enabled, &x.CreatedAt) == nil {
			x.Src = db.FromJSON[[]string](src)
			x.Dst = db.FromJSON[[]string](dst)
			x.Ports = db.FromJSON[[]proto.PortRange](ports)
			if x.Ports == nil {
				x.Ports = []proto.PortRange{}
			}
			out = append(out, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func checkRule(x *ruleRow) error {
	if len(x.Src) == 0 || len(x.Dst) == 0 {
		return fmt.Errorf("a rule needs at least one source and one destination")
	}
	for _, sel := range append(append([]string{}, x.Src...), x.Dst...) {
		if err := policy.ValidateSelector(sel); err != nil {
			return err
		}
	}
	if x.Proto == "" {
		x.Proto = "any"
	}
	switch x.Proto {
	case "any", "tcp", "udp", "icmp":
	default:
		return fmt.Errorf("protocol must be any, tcp, udp or icmp")
	}
	for _, p := range x.Ports {
		if p.First == 0 || p.Last < p.First {
			return fmt.Errorf("bad port range %d-%d", p.First, p.Last)
		}
	}
	if x.Proto == "icmp" {
		x.Ports = nil
	}
	return nil
}

func (s *Server) createRule(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	var req ruleRow
	req.Enabled = true
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := checkRule(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.db.Exec(`INSERT INTO rules(name, src, dst, proto, ports, enabled, created_at) VALUES(?,?,?,?,?,?,?)`,
		req.Name, db.JSON(req.Src), db.JSON(req.Dst), req.Proto, db.JSON(req.Ports), req.Enabled, db.Now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	s.db.Audit(me.Username, "rule.create", fmt.Sprintf("%v -> %v %s", req.Src, req.Dst, req.Proto))
	s.bump()
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) updateRule(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	var req ruleRow
	req.Enabled = true
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := checkRule(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.db.Exec(`UPDATE rules SET name=?, src=?, dst=?, proto=?, ports=?, enabled=? WHERE id=?`,
		req.Name, db.JSON(req.Src), db.JSON(req.Dst), req.Proto, db.JSON(req.Ports), req.Enabled, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "Rule not found")
		return
	}
	s.db.Audit(me.Username, "rule.update", fmt.Sprintf("#%d %v -> %v %s enabled=%v", id, req.Src, req.Dst, req.Proto, req.Enabled))
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	res, _ := s.db.Exec(`DELETE FROM rules WHERE id=?`, id)
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "Rule not found")
		return
	}
	s.db.Audit(me.Username, "rule.delete", fmt.Sprintf("#%d", id))
	s.bump()
	w.WriteHeader(http.StatusNoContent)
}

// matrix shows who can open a connection to whom (any protocol, any port).
func (s *Server) matrix(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	st, err := s.currentState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type entity struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Kind  string `json:"kind"`
		owner int64
		addr  netip.Addr
	}
	var ents []entity
	ids := make([]int64, 0, len(st.peers))
	for id := range st.peers {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return st.peers[ids[i]].Name < st.peers[ids[j]].Name })
	for _, id := range ids {
		p := st.peers[id]
		if !p.Approved {
			continue
		}
		a, _ := netip.ParseAddr(p.OverlayIP)
		ents = append(ents, entity{Key: fmt.Sprintf("peer:%d", id), Label: p.Name, Kind: "peer", owner: id, addr: a})
	}
	for _, sn := range st.model.Subnets {
		if sn.RouterID == 0 {
			continue
		}
		label := fmt.Sprintf("%s %s", st.sites[sn.SiteID], sn.Real)
		ents = append(ents, entity{Key: fmt.Sprintf("subnet:%d", sn.ID), Label: label, Kind: "subnet", owner: sn.RouterID, addr: sn.Mapped.Addr().Next()})
	}
	cells := make([][]bool, len(ents))
	for i, src := range ents {
		cells[i] = make([]bool, len(ents))
		for j, dst := range ents {
			if i == j {
				continue
			}
			v := st.views[dst.owner]
			if v == nil {
				continue
			}
			cells[i][j] = allowedAny(v.Filter, src.addr, dst.addr)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entities": ents, "cells": cells})
}

func allowedAny(filter []proto.FilterRule, src, dst netip.Addr) bool {
	for _, r := range filter {
		var okS, okD bool
		for _, p := range r.Src {
			if pp, err := netip.ParsePrefix(p); err == nil && pp.Contains(src) {
				okS = true
			}
		}
		for _, p := range r.Dst {
			if pp, err := netip.ParsePrefix(p); err == nil && pp.Contains(dst) {
				okD = true
			}
		}
		if okS && okD {
			return true
		}
	}
	return false
}

// ---------- auth keys ----------

type authKeyRow struct {
	ID          int64    `json:"id"`
	Prefix      string   `json:"prefix"`
	Description string   `json:"description"`
	Reusable    bool     `json:"reusable"`
	PreApproved bool     `json:"pre_approved"`
	UsedCount   int      `json:"used_count"`
	Tags        []string `json:"tags"`
	ExpiresAt   *string  `json:"expires_at"`
	Revoked     bool     `json:"revoked"`
	CreatedBy   string   `json:"created_by"`
	CreatedAt   string   `json:"created_at"`
	Key         string   `json:"key,omitempty"` // only in the create answer
}

func (s *Server) listAuthKeys(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	rows, err := s.db.Query(`SELECT id, prefix, description, reusable, pre_approved, used_count, tags, expires_at, revoked, created_by, created_at FROM authkeys ORDER BY id DESC`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []authKeyRow{}
	for rows.Next() {
		var x authKeyRow
		var tags string
		var exp sql.NullString
		if rows.Scan(&x.ID, &x.Prefix, &x.Description, &x.Reusable, &x.PreApproved, &x.UsedCount, &tags, &exp, &x.Revoked, &x.CreatedBy, &x.CreatedAt) == nil {
			x.Tags = db.FromJSON[[]string](tags)
			if x.Tags == nil {
				x.Tags = []string{}
			}
			if exp.Valid {
				x.ExpiresAt = &exp.String
			}
			out = append(out, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createAuthKey(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	var req struct {
		Description  string   `json:"description"`
		Reusable     bool     `json:"reusable"`
		PreApproved  bool     `json:"pre_approved"`
		Tags         []string `json:"tags"`
		ExpiresHours int      `json:"expires_hours"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	key := "spk_" + auth.RandomToken(24)
	var exp any
	if req.ExpiresHours > 0 {
		exp = time.Now().Add(time.Duration(req.ExpiresHours) * time.Hour).UTC().Format(time.RFC3339)
	}
	tags := []string{}
	for _, t := range req.Tags {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, sanitizeName(t))
		}
	}
	res, err := s.db.Exec(`INSERT INTO authkeys(key_hash, prefix, description, reusable, pre_approved, tags, expires_at, created_by, created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		auth.HashToken(key), key[:10], req.Description, req.Reusable, req.PreApproved, db.JSON(tags), exp, me.Username, db.Now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	s.db.Audit(me.Username, "authkey.create", key[:10])
	writeJSON(w, http.StatusCreated, authKeyRow{ID: id, Prefix: key[:10], Key: key, Description: req.Description, Reusable: req.Reusable, PreApproved: req.PreApproved, Tags: tags})
}

func (s *Server) revokeAuthKey(w http.ResponseWriter, r *http.Request, me *sessionUser) {
	id := pathID(r)
	res, _ := s.db.Exec(`UPDATE authkeys SET revoked=1 WHERE id=?`, id)
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "Key not found")
		return
	}
	s.db.Audit(me.Username, "authkey.revoke", fmt.Sprintf("#%d", id))
	w.WriteHeader(http.StatusNoContent)
}

// ---------- audit / settings ----------

func (s *Server) listAudit(w http.ResponseWriter, _ *http.Request, _ *sessionUser) {
	rows, err := s.db.Query(`SELECT id, at, username, action, detail FROM audit ORDER BY id DESC LIMIT 500`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	type row struct {
		ID       int64  `json:"id"`
		At       string `json:"at"`
		Username string `json:"username"`
		Action   string `json:"action"`
		Detail   string `json:"detail"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		if rows.Scan(&x.ID, &x.At, &x.Username, &x.Action, &x.Detail) == nil {
			out = append(out, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request, _ *sessionUser) {
	port, allocs := 0, 0
	if s.relay != nil {
		port, allocs = s.relay.Port(), s.relay.Allocations()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":         Version,
		"overlay_cidr":    s.cfg.OverlayCIDR,
		"mapped_pools":    s.cfg.MappedPools,
		"stun_address":    netJoin(s.stunHost(r), port),
		"turn_enabled":    s.cfg.TURNEnabled,
		"turn_public_ip":  s.cfg.TURNPublicIP,
		"turn_ports":      fmt.Sprintf("%d-%d", s.cfg.TURNMinPort, s.cfg.TURNMaxPort),
		"turn_allocs":     allocs,
		"auto_approve":    s.cfg.AutoApprove,
		"idle_minutes":    s.cfg.IdleMinutes,
		"control_url":     controlURL(r, s.cfg.BasePath),
		"server_time_utc": time.Now().UTC().Format(time.RFC3339),
	})
}

func controlURL(r *http.Request, base string) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host + strings.TrimRight(base, "/")
}
