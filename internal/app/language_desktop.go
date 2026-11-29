//go:build !server

package app

import (
	"net/http"

	"github.com/oioio-space/inkwell/internal/i18n"
)

// requestSystem leaves the system's list alone: the desktop reads it from the system, never from a request
// (rule L-1).
func requestSystem(*i18n.Language, *http.Request) {}
