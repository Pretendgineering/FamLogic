package crypto

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dirs(t *testing.T) (key, data string) {
	t.Helper()
	base := t.TempDir()
	key, data = filepath.Join(base, "keys"), filepath.Join(base, "data")
	for _, d := range []string{key, data} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func TestFirstRunCreatesKeyThenRestartLoadsSameKey(t *testing.T) {
	key, data := dirs(t)
	a, err := OpenMaster(key, data, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenMaster(key, data, false)
	if err != nil {
		t.Fatal(err)
	}
	if a != b || a.ID() != b.ID() {
		t.Fatal("restart changed the key")
	}
	if st, _ := os.Stat(filepath.Join(key, MasterKeyFile)); st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode %v", st.Mode().Perm())
	}
}

func TestRefusesMissingMount(t *testing.T) {
	_, data := dirs(t)
	err := CheckMount(filepath.Join(t.TempDir(), "nope"), data)
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("got %v", err)
	}
	if err := CheckMount("", data); err == nil {
		t.Fatal("empty mount accepted")
	}
}

func TestRefusesMountInsideOrAroundData(t *testing.T) {
	key, data := dirs(t)
	inside := filepath.Join(data, "keys")
	os.MkdirAll(inside, 0o700)
	for name, c := range map[string][2]string{
		"inside":    {inside, data},
		"same":      {data, data},
		"around":    {filepath.Dir(data), data},
		"symlinked": {symlink(t, data), data},
	} {
		if err := CheckMount(c[0], c[1]); err == nil || !strings.Contains(err.Error(), "overlaps") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if err := CheckMount(key, data); err != nil {
		t.Fatalf("separate mount refused: %v", err)
	}
}

func symlink(t *testing.T, target string) string {
	t.Helper()
	l := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, l); err != nil {
		t.Skip("symlinks unavailable")
	}
	return l
}

func TestMissingKeyOnExistingServerIsNotReplaced(t *testing.T) {
	key, data := dirs(t)
	_, err := OpenMaster(key, data, false)
	if err == nil || !strings.Contains(err.Error(), "already has data") {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(key, MasterKeyFile)); err == nil {
		t.Fatal("a key was created for an existing server")
	}
}

func TestDamagedKeyFileIsRefused(t *testing.T) {
	key, data := dirs(t)
	for _, body := range []string{"", "garbage", masterKeyHeader + "\nAAAA\n", "other-header\n" + strings.Repeat("A", 44) + "\n"} {
		os.WriteFile(filepath.Join(key, MasterKeyFile), []byte(body), 0o600)
		_, err := OpenMaster(key, data, true)
		if err == nil || !strings.Contains(err.Error(), "damaged") {
			t.Errorf("body %q: got %v", body, err)
		}
	}
}

func TestStoreMasterNeverOverwrites(t *testing.T) {
	key, _ := dirs(t)
	first, _ := CreateMaster(key)
	other, _ := NewKey()
	if err := StoreMaster(key, other); err == nil {
		t.Fatal("overwrote an existing key")
	}
	got, err := LoadMaster(key)
	if err != nil || got != first {
		t.Fatal("key changed")
	}
	if errors.Is(err, ErrNoKey) {
		t.Fatal("unexpected")
	}
}

func TestKeyNeverPrints(t *testing.T) {
	k, _ := NewKey()
	for _, s := range []string{fmt.Sprint(k), fmt.Sprintf("%v %+v %#v %s", k, k, k, k)} {
		if strings.Contains(s, fmt.Sprintf("%x", k[:4])) {
			t.Fatal("key leaked into output")
		}
	}
	if len(k.ID()) != 16 {
		t.Fatal("id length")
	}
}
