package portmap

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type upnpService struct {
	controlURL  string
	serviceType string
}

type upnpDevice struct {
	Services []struct {
		ServiceType string `xml:"serviceType"`
		ControlURL  string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []upnpDevice `xml:"deviceList>device"`
}

type upnpRoot struct {
	URLBase string     `xml:"URLBase"`
	Device  upnpDevice `xml:"device"`
}

var httpc = &http.Client{Timeout: 3 * time.Second}

// upnpDiscoverAndMap finds an Internet Gateway Device with SSDP and maps port.
func (c *Client) upnpDiscoverAndMap(ctx context.Context, port uint16) (*Mapping, error) {
	locs, err := c.ssdpSearch(ctx)
	if err != nil {
		return nil, err
	}
	if len(locs) == 0 {
		return nil, errors.New("no UPnP gateway answered")
	}
	var errs []string
	for _, loc := range locs {
		svc, err := upnpFindService(ctx, loc)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		m, err := c.upnpMap(ctx, svc, port, port)
		if err == nil {
			return m, nil
		}
		errs = append(errs, err.Error())
	}
	return nil, errors.New(strings.Join(errs, "; "))
}

// ssdpSearch sends M-SEARCH by multicast and to each gateway by unicast, and
// returns the LOCATION URLs of the answers.
func (c *Client) ssdpSearch(ctx context.Context) ([]string, error) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	msg := []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\n" +
		"ST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n" +
		"MAN: \"ssdp:discover\"\r\nMX: 1\r\n\r\n")
	var dsts []string
	if c.SSDPAddr != "" {
		dsts = append(dsts, c.SSDPAddr)
	} else {
		dsts = append(dsts, "239.255.255.250:1900")
	}
	sp := c.SSDPPort
	if sp == 0 {
		sp = 1900
	}
	for _, gw := range c.gateways() {
		dsts = append(dsts, netip.AddrPortFrom(gw, sp).String())
	}
	send := func() {
		for _, d := range dsts {
			if ua, err := net.ResolveUDPAddr("udp4", d); err == nil {
				_, _ = conn.WriteToUDP(msg, ua)
			}
		}
	}
	send()
	end := time.Now().Add(1500 * time.Millisecond)
	if d, ok := ctx.Deadline(); ok && d.Before(end) {
		end = d
	}
	resent := false
	var locs []string
	seen := map[string]bool{}
	buf := make([]byte, 2048)
	for {
		if !resent && time.Until(end) < 1000*time.Millisecond {
			send() // UDP may drop the first one
			resent = true
		}
		_ = conn.SetReadDeadline(minTime(end, time.Now().Add(500*time.Millisecond)))
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if time.Now().Before(end) {
				continue
			}
			break
		}
		if loc := ssdpLocation(buf[:n]); loc != "" && !seen[loc] {
			seen[loc] = true
			locs = append(locs, loc)
		}
	}
	return locs, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// ssdpLocation returns the LOCATION header of an SSDP answer.
func ssdpLocation(b []byte) string {
	for _, line := range strings.Split(string(b), "\r\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "location") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// upnpFindService reads the device description and finds the WAN connection
// service.
func upnpFindService(ctx context.Context, loc string) (*upnpService, error) {
	base, err := url.Parse(loc)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, fmt.Errorf("bad UPnP location %q", loc)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("UPnP description: HTTP %d", resp.StatusCode)
	}
	var root upnpRoot
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&root); err != nil {
		return nil, fmt.Errorf("UPnP description: %v", err)
	}
	if root.URLBase != "" {
		if u, err := url.Parse(root.URLBase); err == nil {
			base = u
		}
	}
	// Prefer WANIPConnection:2, then :1, then WANPPPConnection:1.
	var best *upnpService
	rank := 0
	var walk func(d upnpDevice)
	walk = func(d upnpDevice) {
		for _, s := range d.Services {
			r := 0
			switch {
			case strings.Contains(s.ServiceType, ":WANIPConnection:2"):
				r = 3
			case strings.Contains(s.ServiceType, ":WANIPConnection:1"):
				r = 2
			case strings.Contains(s.ServiceType, ":WANPPPConnection:1"):
				r = 1
			}
			if r > rank {
				if u, err := base.Parse(s.ControlURL); err == nil {
					rank, best = r, &upnpService{controlURL: u.String(), serviceType: strings.TrimSpace(s.ServiceType)}
				}
			}
		}
		for _, sub := range d.Devices {
			walk(sub)
		}
	}
	walk(root.Device)
	if best == nil {
		return nil, errors.New("UPnP device has no WAN connection service")
	}
	return best, nil
}

// upnpMap adds the mapping external -> port on this machine.
func (c *Client) upnpMap(ctx context.Context, svc *upnpService, port, external uint16) (*Mapping, error) {
	u, err := url.Parse(svc.controlURL)
	if err != nil {
		return nil, err
	}
	hostport := u.Host
	if u.Port() == "" {
		hostport = net.JoinHostPort(u.Hostname(), "80")
	}
	gwAP, err := netip.ParseAddrPort(hostport)
	if err != nil {
		return nil, fmt.Errorf("UPnP control URL host %q is not an IP address", u.Host)
	}
	local, err := localAddrFor(gwAP)
	if err != nil {
		return nil, err
	}
	extIP, err := c.upnpExternalIP(ctx, svc)
	if err != nil {
		return nil, err
	}
	lease := int(upnpLifetime / time.Second)
	for try := 0; try < 4; try++ {
		args := [][2]string{
			{"NewRemoteHost", ""},
			{"NewExternalPort", strconv.Itoa(int(external))},
			{"NewProtocol", "UDP"},
			{"NewInternalPort", strconv.Itoa(int(port))},
			{"NewInternalClient", local.String()},
			{"NewEnabled", "1"},
			{"NewPortMappingDescription", "SnatchPark VPN"},
			{"NewLeaseDuration", strconv.Itoa(lease)},
		}
		_, err = soapCall(ctx, svc, "AddPortMapping", args)
		var se *soapError
		switch {
		case err == nil:
			life := time.Duration(lease) * time.Second
			if lease == 0 {
				life = upnpLifetime // permanent: renew anyway, it costs nothing
			}
			return &Mapping{
				Method:   "upnp",
				External: netip.AddrPortFrom(extIP, external),
				Lifetime: life,
				Internal: port,
				local:    local,
				upnp:     svc,
			}, nil
		case errors.As(err, &se) && se.code == 725 && lease != 0:
			lease = 0 // OnlyPermanentLeasesSupported
		case errors.As(err, &se) && (se.code == 718 || se.code == 727):
			external = uint16(1024 + rand.IntN(64511)) // port in use: try another
		default:
			return nil, err
		}
	}
	return nil, err
}

func (c *Client) upnpExternalIP(ctx context.Context, svc *upnpService) (netip.Addr, error) {
	out, err := soapCall(ctx, svc, "GetExternalIPAddress", nil)
	if err != nil {
		return netip.Addr{}, err
	}
	a, err := netip.ParseAddr(strings.TrimSpace(out["NewExternalIPAddress"]))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("UPnP external address %q", out["NewExternalIPAddress"])
	}
	return a.Unmap(), nil
}

func (c *Client) upnpUnmap(ctx context.Context, m *Mapping) error {
	_, err := soapCall(ctx, m.upnp, "DeletePortMapping", [][2]string{
		{"NewRemoteHost", ""},
		{"NewExternalPort", strconv.Itoa(int(m.External.Port()))},
		{"NewProtocol", "UDP"},
	})
	return err
}

type soapError struct {
	code int
	desc string
}

func (e *soapError) Error() string { return fmt.Sprintf("UPnP error %d %s", e.code, e.desc) }

// soapCall calls action and returns the elements of the answer by name.
func soapCall(ctx context.Context, svc *upnpService, action string, args [][2]string) (map[string]string, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>`)
	fmt.Fprintf(&b, `<u:%s xmlns:u="%s">`, action, html.EscapeString(svc.serviceType))
	for _, a := range args {
		fmt.Fprintf(&b, "<%s>%s</%s>", a[0], html.EscapeString(a[1]), a[0])
	}
	fmt.Fprintf(&b, "</u:%s></s:Body></s:Envelope>", action)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, svc.controlURL, strings.NewReader(b.String()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", fmt.Sprintf(`"%s#%s"`, svc.serviceType, action))
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	vals := xmlLeaves(body)
	if resp.StatusCode != http.StatusOK {
		code, _ := strconv.Atoi(vals["errorCode"])
		if code == 0 {
			return nil, fmt.Errorf("UPnP %s: HTTP %d", action, resp.StatusCode)
		}
		return nil, &soapError{code: code, desc: vals["errorDescription"]}
	}
	return vals, nil
}

// xmlLeaves maps the local name of each element with text to its text.
func xmlLeaves(b []byte) map[string]string {
	out := map[string]string{}
	d := xml.NewDecoder(bytes.NewReader(b))
	var name string
	for {
		tok, err := d.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name = t.Name.Local
		case xml.CharData:
			if name != "" {
				if s := strings.TrimSpace(string(t)); s != "" {
					out[name] = s
				}
			}
		case xml.EndElement:
			name = ""
		}
	}
}
