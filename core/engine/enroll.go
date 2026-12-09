package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/monarsh/snatchpark-vpn/core/control"
	"github.com/monarsh/snatchpark-vpn/core/disco"
	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

// Enroll registers this device with an auth key and saves the state file.
// Every peer platform (Linux CLI, OpenWrt, mobile) uses it.
func Enroll(ctx context.Context, statePath, server, authKey, hostname, osName, version string) (*proto.RegisterResponse, error) {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	authKey = strings.TrimSpace(authKey)
	if server == "" || authKey == "" {
		return nil, errors.New("server URL and auth key are required")
	}
	st, err := LoadState(statePath)
	if err != nil {
		return nil, err
	}
	st.EnsureKeys()
	pub, err := PublicKey(st.PrivateKey)
	if err != nil {
		return nil, err
	}
	dpriv, err := disco.ParseKey(st.DiscoPrivate)
	if err != nil {
		return nil, err
	}
	res, err := control.New(server).Register(ctx, proto.RegisterRequest{
		AuthKey: authKey, NodeKey: pub, DiscoKey: disco.Public(dpriv).String(),
		Hostname: hostname, OS: osName, Version: version,
	})
	if err != nil {
		return nil, err
	}
	st.Server = server
	st.PeerID = res.PeerID
	st.NodeToken = res.NodeToken
	st.Hostname = hostname
	if err := SaveState(statePath, st); err != nil {
		return nil, err
	}
	return res, nil
}
