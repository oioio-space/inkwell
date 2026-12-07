package main

import (
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/oioio-space/inkwell/internal/app"
)

func TestInviteRequestsEventEmitted(t *testing.T) {
	var gotName string
	var gotPayload any
	emit := func(name string, payload ...any) bool {
		gotName = name
		if len(payload) == 1 {
			gotPayload = payload[0]
		}
		return true
	}
	requests := []app.JoinRequest{{ID: 7, Peer: "peer", Name: "Mina", Words: [4]string{"one", "two", "three", "four"}}}
	joinRequestsHook(func() func(string, ...any) bool { return emit })(requests)
	if gotName != app.JoinRequestsEvent {
		t.Fatalf("event = %q, want %q", gotName, app.JoinRequestsEvent)
	}
	if !reflect.DeepEqual(gotPayload, requests) {
		t.Fatalf("payload = %#v, want %#v", gotPayload, requests)
	}
}

func TestJoinRequestsHookBeforeApplicationExists(t *testing.T) {
	joinRequestsHook(func() func(string, ...any) bool { return nil })([]app.JoinRequest{{ID: 1}}) // must not panic
}

// TestBoundServicesAreCoded: Wails marshals a service's errors with the service's own MarshalError, never the
// application's, so every bound service must carry the coded one (rule L-9).
func TestBoundServicesAreCoded(t *testing.T) {
	services := boundServices(new(app.Session), new(app.Projects), new(app.PreviewService), new(app.PresentService), new(app.StatsService), new(app.LanguageService))
	want := []any{new(app.Session), new(app.Projects), new(app.PreviewService), new(app.PresentService), new(app.StatsService), new(app.LanguageService)}
	if len(services) != len(want) {
		t.Fatalf("boundServices() has %d services, want %d", len(services), len(want))
	}
	for i, service := range services {
		if got, wantType := reflect.TypeOf(service.Instance()), reflect.TypeOf(want[i]); got != wantType {
			t.Errorf("service %d is %v, want %v", i, got, wantType)
		}
		marshal := reflect.ValueOf(service).FieldByName("options").FieldByName("MarshalError")
		if !marshal.IsValid() || marshal.IsNil() {
			t.Errorf("service %T has no MarshalError: errors reach the webview as \"internal\"", service.Instance())
		}
	}
}

func TestEmitterOfApplication(t *testing.T) {
	var holder atomic.Pointer[application.App]
	if emitterOf(&holder)() != nil {
		t.Error("emitter before the application exists is not nil")
	}
	holder.Store(application.New(application.Options{}))
	if emitterOf(&holder)() == nil {
		t.Error("emitter once the application exists is nil: join requests would never reach the webview")
	}
}

func TestLANIsOptIn(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"", false}, {"0", false}, {"1", true}} {
		t.Setenv(lanEnv, tc.value)
		if got := lanEnabled(); got != tc.want {
			t.Errorf("lanEnabled() with %s=%q = %v, want %v", lanEnv, tc.value, got, tc.want)
		}
	}
}

func TestJoinRequestExpiredHookEmitsRequest(t *testing.T) {
	var gotName string
	var gotPayload any
	emit := func(name string, payload ...any) bool {
		gotName, gotPayload = name, payload[0]
		return true
	}
	request := app.JoinRequest{ID: 7, Name: "Mina"}
	joinRequestExpiredHook(func() func(string, ...any) bool { return emit })(request)
	if gotName != app.JoinRequestExpiredEvent || !reflect.DeepEqual(gotPayload, request) {
		t.Fatalf("emitted %q %#v, want %q %#v", gotName, gotPayload, app.JoinRequestExpiredEvent, request)
	}
	joinRequestExpiredHook(func() func(string, ...any) bool { return nil })(request) // must not panic
}
