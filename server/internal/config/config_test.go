package config

import (
	"encoding/json"
	"fmt"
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

func TestSetupPassword(t *testing.T) {
	base := map[string]string{EnvDataDir: "/d", EnvKeyDir: "/k"}
	c, err := Load(env(base))
	if err != nil || c.SetupPassword != "" {
		t.Fatalf("unset: %+v %v", c, err)
	}
	base[EnvSetupPassword] = "short"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), EnvSetupPassword) {
		t.Fatalf("short: %v", err)
	}
	base[EnvSetupPassword] = "cedar lake setup 2026"
	c, err = Load(env(base))
	if err != nil || c.SetupPassword.Reveal() != "cedar lake setup 2026" {
		t.Fatalf("good: %v", err)
	}
	for _, shown := range []string{fmt.Sprint(c), fmt.Sprintf("%+v %#v", c, c), fmt.Sprint(c.SetupPassword)} {
		if strings.Contains(shown, "cedar lake") {
			t.Fatalf("the setup password printed: %s", shown)
		}
	}
	if b, _ := json.Marshal(c); strings.Contains(string(b), "cedar lake") {
		t.Fatal("the setup password reached JSON")
	}
}

func TestBackupKeep(t *testing.T) {
	base := map[string]string{EnvDataDir: "/d", EnvKeyDir: "/k"}
	get := func(extra string) (Config, error) {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		if extra != "" {
			m[EnvBackupKeep] = extra
		}
		return Load(func(k string) string { return m[k] })
	}
	if c, err := get(""); err != nil || c.BackupKeep != DefaultBackupKeep {
		t.Fatalf("default: %v %v", c.BackupKeep, err)
	}
	if c, err := get("0"); err != nil || c.BackupKeep != 0 {
		t.Fatalf("zero turns it off: %v %v", c.BackupKeep, err)
	}
	if _, err := get("-1"); err == nil {
		t.Fatal("a negative number was accepted")
	}
	if _, err := get("lots"); err == nil {
		t.Fatal("text was accepted")
	}
}
