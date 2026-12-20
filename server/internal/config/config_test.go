package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{EnvDataDir: "/data", EnvKeyDir: "/keys"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.DataDir != "/data" || c.KeyDir != "/keys" || c.Port != DefaultPort || c.PublicURL != "" {
		t.Fatalf("unexpected config %+v", c)
	}
	if DefaultPort == 8080 {
		t.Fatal("default port must not be 8080")
	}
}

func TestValidSettings(t *testing.T) {
	c, err := Load(env(map[string]string{EnvDataDir: "/d", EnvKeyDir: "/k", EnvPort: "9001", EnvPublicURL: "https://famlogic.example.test/"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 9001 || c.PublicURL != "https://famlogic.example.test" {
		t.Fatalf("unexpected config %+v", c)
	}
}

func TestProblemsAreAllReported(t *testing.T) {
	_, err := Load(env(map[string]string{EnvPort: "8080", EnvPublicURL: "not a url"}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{EnvDataDir, EnvKeyDir, "8080", EnvPublicURL} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q: %v", want, err)
		}
	}
}

func TestBadPorts(t *testing.T) {
	for _, p := range []string{"0", "70000", "abc", "-1"} {
		if _, err := Load(env(map[string]string{EnvDataDir: "/d", EnvKeyDir: "/k", EnvPort: p})); err == nil {
			t.Errorf("port %q accepted", p)
		}
	}
}
