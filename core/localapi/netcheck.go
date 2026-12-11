package localapi

import "github.com/monarsh/snatchpark-vpn/core/netcheck"

// STUNServers returns the STUN servers for a network check: those of the
// netmap when the engine runs, else the server host on UDP 3478.
func STUNServers(st State) []string {
	if st.Status != nil && len(st.Status.STUN) > 0 {
		return st.Status.STUN
	}
	return netcheck.STUNFromURL(st.Server)
}
