package p2p

import (
	"log/slog"
	"os"
	"sync"
)

// quicBufferWant is the UDP buffer size QUIC asks the kernel for; it mirrors
// quic-go's desiredBufferSize.
const quicBufferWant = 7 << 20

// quicBufferWarningEnv is the variable that silences quic-go's own message
// about a UDP buffer the kernel did not grant in full.
const quicBufferWarningEnv = "QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING"

// bufferReporter reports, once, a UDP buffer limit below what QUIC asks for.
// quic-go prints the same fact through the standard log package, as an
// error-looking line; the report replaces it with one structured record.
type bufferReporter struct {
	once  sync.Once
	probe func() (recv, send int, ok bool)
}

// processBufferReporter is the reporter shared by New and RunRelay.
var processBufferReporter = &bufferReporter{probe: probeUDPBuffers}

// report probes once per reporter. When the receive or send size granted is
// short it logs one Info record to log and, unless the person set it already,
// turns off quic-go's message. It must run before the first QUIC socket opens.
func (r *bufferReporter) report(log *slog.Logger) {
	r.once.Do(func() {
		recv, send, ok := r.probe()
		if !ok || (recv >= quicBufferWant && send >= quicBufferWant) {
			return
		}
		log.Info("UDP buffers below what QUIC asks for",
			"receive_kib", recv/1024,
			"send_kib", send/1024,
			"wanted_kib", quicBufferWant/1024,
			"raise", "sysctl net.core.rmem_max and net.core.wmem_max")
		if _, set := os.LookupEnv(quicBufferWarningEnv); !set {
			// The only failure is an invalid name, which this one is not.
			_ = os.Setenv(quicBufferWarningEnv, "true")
		}
	})
}
