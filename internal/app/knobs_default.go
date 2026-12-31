//go:build !server

package app

import "github.com/oioio-space/inkwell/internal/transport"

// The test settings of the headless build do not exist here (knobs_server.go).

func testBulk(t transport.Transport) transport.Transport { return t }

func testProjectQuota() int64 { return 0 }
