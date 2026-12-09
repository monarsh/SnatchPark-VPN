package api

import (
	"database/sql"
	"net/netip"
	"sort"
	"time"

	"github.com/monarsh/snatchpark-vpn/pkg/proto"
	"github.com/monarsh/snatchpark-vpn/server/internal/db"
	"github.com/monarsh/snatchpark-vpn/server/internal/policy"
)

// peerRow is one peer as stored.
type peerRow struct {
	ID            int64             `json:"id"`
	Name          string            `json:"name"`
	Hostname      string            `json:"hostname"`
	OS            string            `json:"os"`
	ClientVersion string            `json:"client_version"`
	NodeKey       string            `json:"node_key"`
	DiscoKey      string            `json:"-"`
	OverlayIP     string            `json:"overlay_ip"`
	Tags          []string          `json:"tags"`
	SiteID        int64             `json:"site_id"`
	Approved      bool              `json:"approved"`
	Endpoints     []string          `json:"endpoints"`
	RelayAddr     string            `json:"relay_addr"`
	Paths         []proto.PathStat  `json:"paths"`
	LANAddrs      []string          `json:"lan_addrs"`
	LastSeen      *string           `json:"last_seen"`
	CreatedAt     string            `json:"created_at"`
	Online        bool              `json:"online"`
	SiteName      string            `json:"site_name,omitempty"`
	Extra         map[string]string `json:"-"`
}

const peerCols = `id, name, hostname, os, client_version, node_key, disco_key, overlay_ip, tags, COALESCE(site_id,0), approved, endpoints, relay_addr, paths, lan_addrs, last_seen, created_at`

func scanPeer(row interface{ Scan(...any) error }) (*peerRow, error) {
	var p peerRow
	var tags, eps, paths, lans string
	var last sql.NullString
	if err := row.Scan(&p.ID, &p.Name, &p.Hostname, &p.OS, &p.ClientVersion, &p.NodeKey, &p.DiscoKey, &p.OverlayIP, &tags, &p.SiteID, &p.Approved, &eps, &p.RelayAddr, &paths, &lans, &last, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.Tags = db.FromJSON[[]string](tags)
	p.Endpoints = db.FromJSON[[]string](eps)
	p.Paths = db.FromJSON[[]proto.PathStat](paths)
	p.LANAddrs = db.FromJSON[[]string](lans)
	if p.Tags == nil {
		p.Tags = []string{}
	}
	if last.Valid {
		p.LastSeen = &last.String
	}
	return &p, nil
}

// state is the computed network for one configuration version.
type state struct {
	version uint64
	model   *policy.Model
	views   map[int64]*policy.View
	peers   map[int64]*peerRow
	sites   map[int64]string
}

func (s *Server) loadPeers() ([]*peerRow, error) {
	rows, err := s.db.Query(`SELECT ` + peerCols + ` FROM peers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*peerRow
	for rows.Next() {
		p, err := scanPeer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// currentState returns the computed state, building it when needed.
func (s *Server) currentState() (*state, error) {
	s.mu.Lock()
	if s.state != nil {
		st := s.state
		s.mu.Unlock()
		return st, nil
	}
	ver := s.version
	s.mu.Unlock()

	st := &state{version: ver, model: &policy.Model{}, peers: map[int64]*peerRow{}, sites: map[int64]string{}}
	peers, err := s.loadPeers()
	if err != nil {
		return nil, err
	}
	for _, p := range peers {
		st.peers[p.ID] = p
		ip, _ := netip.ParseAddr(p.OverlayIP)
		st.model.Peers = append(st.model.Peers, policy.Peer{ID: p.ID, Name: p.Name, OverlayIP: ip, Tags: p.Tags, SiteID: p.SiteID, Approved: p.Approved})
	}

	rows, err := s.db.Query(`SELECT id, name, intra_site, snat FROM sites`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x policy.Site
		if err := rows.Scan(&x.ID, &x.Name, &x.IntraSite, &x.SNAT); err == nil {
			st.model.Sites = append(st.model.Sites, x)
			st.sites[x.ID] = x.Name
		}
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, site_id, real_cidr, mapped_cidr, COALESCE(router_peer_id,0) FROM subnets`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x policy.Subnet
		var real, mapped string
		if err := rows.Scan(&x.ID, &x.SiteID, &real, &mapped, &x.RouterID); err == nil {
			x.Real, _ = netip.ParsePrefix(real)
			x.Mapped, _ = netip.ParsePrefix(mapped)
			st.model.Subnets = append(st.model.Subnets, x)
		}
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, name, members FROM groups_`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x policy.Group
		var m string
		if err := rows.Scan(&x.ID, &x.Name, &m); err == nil {
			x.Members = db.FromJSON[[]int64](m)
			st.model.Groups = append(st.model.Groups, x)
		}
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, src, dst, proto, ports, enabled FROM rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x policy.Rule
		var src, dst, ports string
		if err := rows.Scan(&x.ID, &src, &dst, &x.Proto, &ports, &x.Enabled); err == nil {
			x.Src = db.FromJSON[[]string](src)
			x.Dst = db.FromJSON[[]string](dst)
			x.Ports = db.FromJSON[[]proto.PortRange](ports)
			st.model.Rules = append(st.model.Rules, x)
		}
	}
	rows.Close()

	st.views = policy.Compute(st.model)

	s.mu.Lock()
	if s.version == ver {
		s.state = st
	}
	s.mu.Unlock()
	return st, nil
}

func (s *Server) isOnline(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.online[id]
	return ok && time.Since(t) < 70*time.Second
}

// buildNetmap returns the netmap of one peer.
func (s *Server) buildNetmap(st *state, peerID int64, stunHost string) *proto.Netmap {
	self := st.peers[peerID]
	nm := &proto.Netmap{
		Version:     st.version,
		OverlayCIDR: s.cfg.Overlay().String(),
		Peers:       []proto.PeerInfo{},
		Routes:      []string{},
		Filter:      []proto.FilterRule{},
		SiteNAT:     []proto.NATMapping{},
	}
	if self == nil {
		return nm
	}
	nm.Self = s.peerInfo(st, self)
	nm.Approved = self.Approved
	if !self.Approved {
		nm.Message = "Waiting for an admin to approve this peer."
		return nm
	}
	if s.relay != nil && stunHost != "" {
		addr := netJoin(stunHost, s.relay.Port())
		nm.STUN = []string{addr}
		if s.cfg.TURNEnabled {
			u, p := s.relay.Credentials(peerID, 24*time.Hour)
			nm.TURN = &proto.TURNInfo{Addr: addr, Username: u, Password: p, Realm: s.cfg.TURNRealm}
		}
	}
	v := st.views[peerID]
	if v == nil {
		return nm
	}
	ids := make([]int64, 0, len(v.Peers))
	for id := range v.Peers {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if p := st.peers[id]; p != nil && p.Approved {
			nm.Peers = append(nm.Peers, s.peerInfo(st, p))
		}
	}
	for r := range v.Routes {
		nm.Routes = append(nm.Routes, r.String())
	}
	sort.Strings(nm.Routes)
	nm.Filter = append(nm.Filter, v.Filter...)
	nm.SiteNAT = append(nm.SiteNAT, v.NAT...)
	nm.SNAT = v.SNAT
	return nm
}

func (s *Server) peerInfo(st *state, p *peerRow) proto.PeerInfo {
	return proto.PeerInfo{
		ID: p.ID, Name: p.Name, NodeKey: p.NodeKey, DiscoKey: p.DiscoKey,
		OverlayIP: p.OverlayIP, AllowedIPs: policy.AllowedIPs(st.model, p.ID),
		Endpoints: p.Endpoints, RelayAddr: p.RelayAddr, Online: s.isOnline(p.ID),
		Site: st.sites[p.SiteID],
	}
}
