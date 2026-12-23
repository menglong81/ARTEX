package server

import (
	"strings"
	"testing"
)

// callbackHost resolves the platform callback address the TARGET dials back to.
// Only the reverse-tunnel adapters (chisel) and the egress probe need it. This
// test pins the resolution contract; the adapter-level gating is exercised by
// tunnel_deploy's branch structure (suo5 never calls it).
func TestCallbackHostResolution(t *testing.T) {
	cases := []struct {
		name, env, want string
		wantErr         bool
	}{
		{"unset", "", "", true},
		{"host:port", "10.10.30.1:8788", "10.10.30.1", false},
		{"bare host", "10.10.30.1", "10.10.30.1", false},
		{"whitespace", "  10.10.30.1:8788  ", "10.10.30.1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("ARTEX_CALLBACK_ADDR", c.env)
			got, err := callbackHost()
			if c.wantErr {
				if err == nil {
					t.Fatalf("want an error, got host %q", got)
				}
				if !strings.Contains(err.Error(), "ARTEX_CALLBACK_ADDR") {
					t.Errorf("error should name the setting: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Errorf("callbackHost() = %q, want %q", got, c.want)
			}
		})
	}
}
