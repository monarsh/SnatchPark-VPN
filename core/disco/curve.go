package disco

import "golang.org/x/crypto/curve25519"

func curve25519ScalarBaseMult(dst, scalar *[32]byte) {
	out, err := curve25519.X25519(scalar[:], curve25519.Basepoint)
	if err != nil {
		panic(err)
	}
	copy(dst[:], out)
}
