//go:build rdv2runit

package invite

// RDV2-6: rendezvousFault keeps a local diagnosis without a byte of the server (spec §8.4.4; plan
// docs/plans/2026-12-22-rdv2-handshake-error-text.md, « Design »). Each cause below is of the type Go or
// coder/websocket returns for that failure, and carries causeMarker in every text it has (as a resolver, a server
// certificate, a close frame or a status line would); the fault names the class, never the text. The end-to-end cases
// are RDV2-1 and RDV2-2; this table reaches the classes no loopback server makes deterministically (a resolver's
// answer, a timeout that is not the context's). Freeze guard: the build tag of the first line (its own tag, as the
// function does not exist before the implementation), removed by the implementation (gates/RDV2.toml, criterion
// structure).

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/coder/websocket"
)

const causeMarker = "rdv2-cause-marker-5e1a"

// markedTimeout is a net.Error whose deadline passed, the context's or not.
type markedTimeout struct{}

func (markedTimeout) Error() string   { return "i/o timeout " + causeMarker }
func (markedTimeout) Timeout() bool   { return true }
func (markedTimeout) Temporary() bool { return true }

func TestRDV2_6FaultClassCarriesNoServerByte(t *testing.T) {
	marked := &http.Response{StatusCode: http.StatusServiceUnavailable, Status: "503 " + causeMarker}
	switched := &http.Response{StatusCode: http.StatusSwitchingProtocols, Status: "101 " + causeMarker}
	for name, c := range map[string]struct {
		step  string
		resp  *http.Response
		cause error
		want  string
		is    error
	}{
		"name": {"handshake", nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{
			Err: "no such host " + causeMarker, Name: causeMarker + ".example", Server: causeMarker, IsNotFound: true,
		}}, "name not resolved", nil},
		"connection-refused": {"handshake", nil, &net.OpError{Op: "dial", Net: "tcp", Err: &os.SyscallError{
			Syscall: "connect " + causeMarker, Err: syscall.ECONNREFUSED,
		}}, "connection refused", nil},
		"certificate": {"handshake", nil, &tls.CertificateVerificationError{Err: x509.HostnameError{
			Certificate: &x509.Certificate{DNSNames: []string{causeMarker + ".example"}}, Host: "localhost",
		}}, "certificate refused", nil},
		"timeout": {"handshake", nil, fmt.Errorf("dial %s: %w", causeMarker, markedTimeout{}), "timed out", nil},
		"status":  {"handshake", marked, errors.New(causeMarker), "expected 101, got 503", nil},
		"refused": {"handshake", switched, errors.New(causeMarker), "refused", nil},
		"close": {
			"read", nil,
			websocket.CloseError{Code: 4000, Reason: causeMarker},
			"closed with status 4000", nil,
		},
		"too-big": {"read", nil, fmt.Errorf("%w: %s", websocket.ErrMessageTooBig, causeMarker), "frame too large", nil},
		"other":   {"write", nil, errors.New(causeMarker), "failed", nil},
		"deadline": {
			"handshake", nil, fmt.Errorf("Get %q: %w", causeMarker, context.DeadlineExceeded),
			context.DeadlineExceeded.Error(), context.DeadlineExceeded,
		},
		"canceled": {
			"handshake", nil, fmt.Errorf("Get %q: %w", causeMarker, context.Canceled),
			context.Canceled.Error(), context.Canceled,
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := rendezvousFault(c.step, c.resp, c.cause)
			if want := "invite: rendezvous server: " + c.step + ": " + c.want; err.Error() != want {
				t.Errorf("rendezvousFault = %q, want %q", err, want)
			}
			if !errors.Is(err, ErrRendezvous) || c.is != nil && !errors.Is(err, c.is) {
				t.Errorf("rendezvousFault = %v, want ErrRendezvous in its chain, and %v", err, c.is)
			}
			for _, s := range faultChain(err) {
				if strings.Contains(s, causeMarker) {
					t.Errorf("an error of the chain carries the cause's text: %q", s)
				}
			}
		})
	}
}

// faultChain returns the text of err and of every error in its chain, through both Unwrap() error and
// Unwrap() []error (a fault keeps a context's end beside ErrRendezvous: two %w).
func faultChain(err error) []string {
	if err == nil {
		return nil
	}
	out := []string{err.Error()}
	switch u := err.(type) { //nolint:errorlint // walking the chain itself.
	case interface{ Unwrap() error }:
		out = append(out, faultChain(u.Unwrap())...)
	case interface{ Unwrap() []error }:
		for _, e := range u.Unwrap() {
			out = append(out, faultChain(e)...)
		}
	}
	return out
}
