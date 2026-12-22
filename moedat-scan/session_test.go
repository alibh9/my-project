package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alibh9/my-project/moedat-scan/adapter"
)

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatal("timed out: " + what)
}

func TestClearOnlyWithEngineStopped(t *testing.T) {
	s := newSession(adapter.OpenSim(true), "sim", true)
	if err := s.clear(0); err != errReadOnly {
		t.Fatalf("read-only mode: %v", err)
	}
	s.allowClear(true)
	if err := s.clear(0); err == nil {
		t.Fatal("cleared before any reading arrived")
	}
	waitFor(t, "codes", func() bool { v := s.view(time.Now()); return len(v.Nodes) == 1 && len(v.Nodes[0].Logged) == 2 })
	if err := s.clear(0); err != errEngineRunning {
		t.Fatalf("running engine: %v", err)
	}
	s.close()

	s = newSession(adapter.OpenSim(false), "sim", true)
	defer s.close()
	s.allowClear(true)
	waitFor(t, "codes", func() bool { v := s.view(time.Now()); return len(v.Nodes) == 1 && len(v.Nodes[0].Active) == 2 })
	waitFor(t, "clear accepted", func() bool { return s.clear(0) == nil })
	waitFor(t, "codes gone", func() bool {
		n := s.view(time.Now()).Nodes[0]
		return n.Clear == "ok" && len(n.Active) == 0 && len(n.Logged) == 0
	})
}

func TestAPIRejectsOtherSites(t *testing.T) {
	s := &server{token: "T", host: "127.0.0.1:1"}
	for _, c := range []struct {
		host, token string
		want        int
	}{{"127.0.0.1:1", "T", 200}, {"127.0.0.1:1", "", 403}, {"evil.example", "T", 403}} {
		r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		r.Host = c.host
		r.Header.Set("X-Token", c.token)
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%+v: got %d", c, w.Code)
		}
	}
}
