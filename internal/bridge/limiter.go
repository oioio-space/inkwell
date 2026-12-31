package bridge

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// logInterval is the minimum time between two logs of the same reason.
const logInterval = time.Second

// limiter lets one event per reason through each [logInterval] and counts the
// ones it suppressed, so a hostile webview cannot flood the log. The zero
// value is ready to use.
type limiter struct {
	reasons map[string]*limit
	mu      sync.Mutex
}

type limit struct {
	last       time.Time
	suppressed int
}

// allow reports whether an event of the given reason may be logged now. When
// it may, suppressed is the number of events of that reason dropped since the
// previous allowed one.
func (l *limiter) allow(reason string) (suppressed int, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.reasons == nil {
		l.reasons = make(map[string]*limit)
	}
	s := l.reasons[reason]
	if s == nil {
		s = new(limit)
		l.reasons[reason] = s
	}
	now := time.Now()
	if !s.last.IsZero() && now.Sub(s.last) < logInterval {
		s.suppressed++
		return 0, false
	}
	suppressed, s.last, s.suppressed = s.suppressed, now, 0
	return suppressed, true
}

// log writes msg to log unless the limiter holds it back, adding the count of those suppressed
// since the last one. msg is the reason of the limit: it must be a constant, and args must never
// carry payload bytes.
func (l *limiter) log(log *slog.Logger, level slog.Level, msg string, args ...any) {
	if n, ok := l.allow(msg); ok {
		if n > 0 {
			args = append(args, "suppressed", n)
		}
		log.Log(context.Background(), level, msg, args...)
	}
}
