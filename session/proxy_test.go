package session

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/network"
)

type proxyEngine struct{ info engine.Info }

func (e proxyEngine) PrepareRuntime(engine.Options) (engine.Plan, func() error, error) {
	exe, _ := os.Executable()
	return engine.Plan{
		Info:      e.info,
		Binary:    exe,
		Args:      []string{"-test.run=TestCoreProcess", "--", "run"},
		CheckArgs: []string{"-test.run=TestCoreProcess", "--", "check"},
		Env:       []string{"VEER_TEST_CORE=1"},
	}, func() error { return nil }, nil
}

func newFakeController(t *testing.T, info engine.Info) *Controller {
	t.Helper()
	c := New(proxyEngine{info: info})
	c.prepareDNS = func(context.Context, []string, string) (network.DNSChange, error) { return fakeDNS{}, nil }
	c.prepareTUN = func(string) (func(context.Context) error, error) {
		return func(context.Context) error { return nil }, nil
	}
	return c
}

type fakeProxyChange struct {
	applied, restored    int
	applyErr, restoreErr error
}

func (p *fakeProxyChange) Apply(context.Context) error   { p.applied++; return p.applyErr }
func (p *fakeProxyChange) Restore(context.Context) error { p.restored++; return p.restoreErr }

func TestSystemProxyAppliesOnlyWithoutTUNAndRestores(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		info                   engine.Info
		wantPrepare, wantApply bool
	}{
		{"socks", engine.Info{ProxyEndpoint: "127.0.0.1:1080"}, true, true},
		{"tun and socks", engine.Info{TUN: true, ProxyEndpoint: "127.0.0.1:1080"}, false, false},
		{"no proxy", engine.Info{}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := newFakeController(t, tc.info)
			proxy := &fakeProxyChange{}
			prepared := false
			backend.prepareProxy = func(context.Context, string, string) (network.ProxyChange, error) { prepared = true; return proxy, nil }
			if err := backend.Start(t.Context(), engine.Options{}); err != nil {
				t.Fatal(err)
			}
			if prepared != tc.wantPrepare || (proxy.applied > 0) != tc.wantApply {
				t.Fatalf("prepare=%v apply=%d", prepared, proxy.applied)
			}
			if err := backend.Stop(t.Context()); err != nil {
				t.Fatal(err)
			}
			if tc.wantApply && proxy.restored != 1 {
				t.Fatalf("restore=%d", proxy.restored)
			}
		})
	}
}

func TestSystemProxyApplyFailureStopsSession(t *testing.T) {
	backend := newFakeController(t, engine.Info{ProxyEndpoint: "127.0.0.1:1080"})
	proxy := &fakeProxyChange{applyErr: errors.New("proxy denied")}
	backend.prepareProxy = func(context.Context, string, string) (network.ProxyChange, error) { return proxy, nil }
	if err := backend.Start(t.Context(), engine.Options{}); err == nil {
		t.Fatal("proxy failure was ignored")
	}
	if proxy.applied != 1 || proxy.restored != 1 {
		t.Fatalf("proxy lifecycle: %+v", proxy)
	}
}

func TestUnavailableSystemProxyKeepsLocalCoreRunning(t *testing.T) {
	backend := newFakeController(t, engine.Info{ProxyEndpoint: "127.0.0.1:10808"})
	backend.prepareProxy = func(context.Context, string, string) (network.ProxyChange, error) {
		return nil, network.ErrProxyUnavailable
	}
	if err := backend.Start(t.Context(), engine.Options{}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := backend.Stop(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	s := backend.Snapshot()
	if s.State != Running || s.PID == 0 {
		t.Fatalf("local core not running: %+v", s)
	}
	found := false
	for _, line := range s.Logs {
		found = found || strings.Contains(line, "System proxy unavailable")
	}
	if !found {
		t.Fatal("missing system proxy warning")
	}
}

func TestSystemProxyReadFailureStillBlocksStartup(t *testing.T) {
	backend := newFakeController(t, engine.Info{ProxyEndpoint: "127.0.0.1:10808"})
	want := errors.New("permission denied")
	backend.prepareProxy = func(context.Context, string, string) (network.ProxyChange, error) { return nil, want }
	if err := backend.Start(t.Context(), engine.Options{}); !errors.Is(err, want) {
		t.Fatalf("read failure lost: %v", err)
	}
	if backend.Snapshot().PID != 0 {
		t.Fatal("core started despite failed settings snapshot")
	}
}

func TestStopRetriesFailedRestorationBeforeReconnect(t *testing.T) {
	backend := newFakeController(t, engine.Info{ProxyEndpoint: "127.0.0.1:1080"})
	proxy := &fakeProxyChange{restoreErr: errors.New("temporarily denied")}
	backend.prepareProxy = func(context.Context, string, string) (network.ProxyChange, error) { return proxy, nil }
	if err := backend.Start(t.Context(), engine.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := backend.Stop(t.Context()); err == nil {
		t.Fatal("restoration failure was ignored")
	}
	if !backend.Snapshot().CleanupPending {
		t.Fatal("lost original restoration state")
	}
	if err := backend.Start(t.Context(), engine.Options{}); err == nil {
		t.Fatal("reconnected before restoration")
	}
	proxy.restoreErr = nil
	if err := backend.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if proxy.restored != 2 || backend.Snapshot().CleanupPending ||
		backend.Snapshot().State != Stopped {
		t.Fatalf("restoration was not retried: %+v", backend.Snapshot())
	}
	if err := backend.Start(t.Context(), engine.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := backend.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
}
