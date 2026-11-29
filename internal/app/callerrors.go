package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// runtimePath is where the webview's binding calls go (Wails v3's HTTP transport).
const runtimePath = "/wails/runtime"

// QuietCallErrors returns asset-server middleware that keeps Go's error texts out of the webview (I18N1-b rule
// L-9): Wails puts a binding's err.Error() in its CallError's message, beside the cause i18n.MarshalError writes; the
// message is emptied, the code (cause) and the kind kept. A plain-text error answer loses its text. Results and every
// other request pass untouched.
func QuietCallErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != runtimePath {
			next.ServeHTTP(w, r)
			return
		}
		q := &quietWriter{ResponseWriter: w}
		next.ServeHTTP(q, r)
		q.finish()
	})
}

// quietWriter passes a successful answer through and holds an error answer until it is cleaned.
type quietWriter struct {
	http.ResponseWriter
	status int
	held   *bytes.Buffer // set once an error status is written
}

func (q *quietWriter) WriteHeader(status int) {
	q.status = status
	if status < http.StatusBadRequest {
		q.ResponseWriter.WriteHeader(status)
		return
	}
	q.held = &bytes.Buffer{}
}

func (q *quietWriter) Write(b []byte) (int, error) {
	if q.status == 0 {
		q.WriteHeader(http.StatusOK)
	}
	if q.held != nil {
		return q.held.Write(b)
	}
	return q.ResponseWriter.Write(b)
}

func (q *quietWriter) finish() {
	if q.held == nil {
		return
	}
	var body []byte
	if strings.HasPrefix(q.Header().Get("Content-Type"), "application/json") {
		var e map[string]json.RawMessage
		if json.Unmarshal(q.held.Bytes(), &e) == nil {
			e["message"] = json.RawMessage(`""`)
			body, _ = json.Marshal(e)
		}
	}
	q.Header().Set("Content-Length", strconv.Itoa(len(body)))
	q.ResponseWriter.WriteHeader(q.status)
	_, _ = q.ResponseWriter.Write(body)
}
