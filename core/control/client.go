// Package control is the peer side of the control API.
package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

// ErrUnauthorized means the node token is no longer valid (peer deleted).
var ErrUnauthorized = errors.New("control: node token refused, enroll again")

// Client talks to the control server.
type Client struct {
	Server string // base URL, for example https://vpn.example.com
	HTTP   *http.Client
}

// New returns a client with sane timeouts.
func New(server string) *Client {
	return &Client{Server: strings.TrimRight(server, "/"), HTTP: &http.Client{Timeout: 60 * time.Second}}
}

func (c *Client) do(ctx context.Context, path, token string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Server+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode == http.StatusUnauthorized && token != "" {
		return ErrUnauthorized
	}
	if res.StatusCode >= 300 {
		var e struct{ Error string }
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			return fmt.Errorf("control: %s", e.Error)
		}
		return fmt.Errorf("control: HTTP %d", res.StatusCode)
	}
	if out == nil || len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}

// Register enrolls this peer with an auth key.
func (c *Client) Register(ctx context.Context, req proto.RegisterRequest) (*proto.RegisterResponse, error) {
	var out proto.RegisterResponse
	if err := c.do(ctx, "/api/v1/register", "", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Poll sends our state and waits for a netmap.
func (c *Client) Poll(ctx context.Context, token string, req proto.PollRequest) (*proto.Netmap, error) {
	var out proto.Netmap
	if err := c.do(ctx, "/api/v1/poll", token, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CallMeMaybe asks a peer to ping us.
func (c *Client) CallMeMaybe(ctx context.Context, token string, peerID int64) error {
	return c.do(ctx, "/api/v1/callmemaybe", token, proto.CallMeMaybe{PeerID: peerID}, nil)
}
