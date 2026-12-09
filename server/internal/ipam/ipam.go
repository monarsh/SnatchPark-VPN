// Package ipam allocates overlay addresses and mapped site ranges.
package ipam

import (
	"errors"
	"fmt"
	"math/big"
	"net/netip"
)

// Overlaps reports whether two prefixes share any address.
func Overlaps(a, b netip.Prefix) bool {
	return a.Overlaps(b)
}

// AllocOverlay returns the first free host address in cidr.
// The network address and the first host (.1, kept for the server) are skipped.
func AllocOverlay(cidr netip.Prefix, used map[netip.Addr]bool) (netip.Addr, error) {
	cidr = cidr.Masked()
	a := cidr.Addr().Next().Next()
	for cidr.Contains(a) {
		next := a.Next()
		if !cidr.Contains(next) { // broadcast address
			break
		}
		if !used[a] {
			return a, nil
		}
		a = next
	}
	return netip.Addr{}, fmt.Errorf("overlay range %s is full", cidr)
}

// AllocMapped finds a free block of the same size as real inside one of pools.
// The block must not overlap any prefix in used.
func AllocMapped(real netip.Prefix, pools, used []netip.Prefix) (netip.Prefix, error) {
	if !real.Addr().Is4() {
		return netip.Prefix{}, errors.New("only IPv4 subnets are supported")
	}
	bits := real.Bits()
	for _, pool := range pools {
		pool = pool.Masked()
		if pool.Bits() > bits {
			continue // pool smaller than the subnet
		}
		step := new(big.Int).Lsh(big.NewInt(1), uint(32-bits))
		start := new(big.Int).SetBytes(pool.Addr().AsSlice())
		count := new(big.Int).Lsh(big.NewInt(1), uint(bits-pool.Bits()))
		for i := int64(0); i < count.Int64(); i++ {
			v := new(big.Int).Add(start, new(big.Int).Mul(step, big.NewInt(i)))
			cand := netip.PrefixFrom(addrFromInt(v), bits)
			free := true
			for _, u := range used {
				if cand.Overlaps(u) {
					free = false
					break
				}
			}
			if free {
				return cand, nil
			}
		}
	}
	return netip.Prefix{}, fmt.Errorf("no free /%d block in the mapped pools; set the mapped CIDR by hand or add a pool", bits)
}

// ValidateMapped checks a mapped CIDR given by the admin.
func ValidateMapped(real, mapped netip.Prefix, used []netip.Prefix) error {
	if real.Bits() != mapped.Bits() {
		return fmt.Errorf("mapped CIDR /%d must be the same size as the real CIDR /%d", mapped.Bits(), real.Bits())
	}
	if mapped.Masked() != mapped {
		return fmt.Errorf("mapped CIDR %s is not a network address (use %s)", mapped, mapped.Masked())
	}
	for _, u := range used {
		if mapped.Overlaps(u) {
			return fmt.Errorf("mapped CIDR %s overlaps %s", mapped, u)
		}
	}
	return nil
}

// Translate moves addr from prefix from into prefix to, keeping the host bits.
func Translate(addr netip.Addr, from, to netip.Prefix) netip.Addr {
	a := addr.As4()
	t := to.Masked().Addr().As4()
	bits := from.Bits()
	var out [4]byte
	for i := 0; i < 4; i++ {
		mask := byte(0)
		for b := 0; b < 8; b++ {
			if i*8+b < bits {
				mask |= 0x80 >> b
			}
		}
		out[i] = (t[i] & mask) | (a[i] &^ mask)
	}
	return netip.AddrFrom4(out)
}

func addrFromInt(v *big.Int) netip.Addr {
	b := v.Bytes()
	var out [4]byte
	copy(out[4-len(b):], b)
	return netip.AddrFrom4(out)
}
