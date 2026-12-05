package p2p

import (
	"crypto/tls"
	"errors"
	"fmt"
)

// errClassicalKEX is the reason a link is refused when its TLS 1.3 handshake did not establish its keys with the
// hybrid group X25519MLKEM768 (spec §1.4.3, RFC 10024): its traffic could be recorded now and decrypted once a
// quantum computer breaks X25519 alone.
var errClassicalKEX = errors.New("p2p: link key exchange is not X25519MLKEM768")

// requireHybridKEX accepts a completed TLS 1.3 handshake whose keys come from a fresh X25519MLKEM768 exchange, and
// returns errClassicalKEX otherwise. A resumed session is refused too: its keys come from an earlier handshake this
// state says nothing about (our links never resume: go-libp2p disables session tickets on both sides).
func requireHybridKEX(cs tls.ConnectionState) error {
	switch {
	case !cs.HandshakeComplete:
		return fmt.Errorf("%w: handshake not complete", errClassicalKEX)
	case cs.DidResume:
		return fmt.Errorf("%w: resumed session", errClassicalKEX)
	case cs.CurveID != tls.X25519MLKEM768:
		return fmt.Errorf("%w: negotiated %v", errClassicalKEX, cs.CurveID)
	}
	return nil
}
