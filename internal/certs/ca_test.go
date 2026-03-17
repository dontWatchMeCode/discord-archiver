package certs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateForDBCreatesAndReloadsCA(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "archive.db")

	first, err := LoadOrCreateForDB(dbPath)
	if err != nil {
		t.Fatalf("create CA: %v", err)
	}
	if !first.Created {
		t.Fatalf("expected first call to create CA")
	}

	second, err := LoadOrCreateForDB(dbPath)
	if err != nil {
		t.Fatalf("reload CA: %v", err)
	}
	if second.Created {
		t.Fatalf("expected second call to load existing CA")
	}

	if first.CertPath != second.CertPath || first.KeyPath != second.KeyPath {
		t.Fatalf("expected same CA paths after reload")
	}

	if len(second.Certificate.Certificate) == 0 {
		t.Fatalf("expected loaded CA certificate data")
	}
	if info, err := osStat(second.KeyPath); err != nil {
		t.Fatalf("stat key: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected key mode 0600, got %o", info.Mode().Perm())
	}
}

func TestLoadOrCreateForDBRejectsIncompleteState(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "archive.db")
	certPath := filepath.Join(dir, CertFileName)

	if err := osWriteFile(certPath, []byte("bad cert"), 0o644); err != nil {
		t.Fatalf("write broken cert: %v", err)
	}

	if _, err := LoadOrCreateForDB(dbPath); err == nil {
		t.Fatalf("expected incomplete CA state error")
	}
}

var osStat = os.Stat
var osWriteFile = os.WriteFile
