package backup

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tarEntry struct {
	name     string
	body     string
	mode     int64
	typeflag byte
}

func writeTarGz(t *testing.T, name string, entries []tarEntry) {
	t.Helper()
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		typeflag := e.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     e.mode,
			Typeflag: typeflag,
		}
		if typeflag == tar.TypeReg || typeflag == tar.TypeRegA {
			hdr.Size = int64(len(e.body))
			if hdr.Mode == 0 {
				hdr.Mode = 0o600
			}
		}
		if typeflag == tar.TypeSymlink || typeflag == tar.TypeLink {
			hdr.Linkname = "target"
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Size > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCleanMemberName(t *testing.T) {
	ok := map[string]string{
		"./":                                 "",
		".":                                  "",
		"./db.sql":                           "db.sql",
		"db.sql":                             "db.sql",
		"./manifest.json":                    "manifest.json",
		"./etc-bastion/config.yaml":          "etc-bastion/config.yaml",
		"./var-lib-bastion/certs/acme/x.key": "var-lib-bastion/certs/acme/x.key",
	}
	for in, want := range ok {
		got, err := cleanMemberName(in)
		if err != nil {
			t.Errorf("%q: unexpected error: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	bad := []string{
		"/etc/passwd",
		"../evil",
		"./etc-bastion/../../evil",
		"./usr/bin/evil",
		"other/file",
	}
	for _, in := range bad {
		if _, err := cleanMemberName(in); err == nil {
			t.Errorf("%q: expected an error", in)
		}
	}
}

func TestExtractArchiveValid(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "backup.tar.gz")
	writeTarGz(t, archive, []tarEntry{
		{name: "./", mode: 0o700, typeflag: tar.TypeDir},
		{name: "./db.sql", body: "select 1;\n", mode: 0o600},
		{name: "./manifest.json", body: "{}\n", mode: 0o640},
		{name: "./etc-bastion/config.yaml", body: "server: {}\n", mode: 0o640},
		{name: "./var-lib-bastion/certs/acme/user.key", body: "secret", mode: 0o600},
	})
	dst := t.TempDir()
	if err := extractArchive(archive, dst); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"db.sql":                              "select 1;\n",
		"etc-bastion/config.yaml":             "server: {}\n",
		"var-lib-bastion/certs/acme/user.key": "secret",
	} {
		b, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(b) != want {
			t.Errorf("%s: got %q, want %q", name, b, want)
		}
	}
	// World permissions must never survive the extraction.
	info, err := os.Stat(filepath.Join(dst, "etc-bastion/config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o007 != 0 {
		t.Errorf("config.yaml mode %o is world-accessible", info.Mode().Perm())
	}
}

func TestExtractArchiveRejectsUnsafeMembers(t *testing.T) {
	cases := []struct {
		name  string
		entry tarEntry
	}{
		{"traversal", tarEntry{name: "./../evil", body: "x", mode: 0o600}},
		{"absolute", tarEntry{name: "/etc/passwd", body: "x", mode: 0o600}},
		{"outside", tarEntry{name: "./usr/bin/evil", body: "x", mode: 0o600}},
		{"symlink", tarEntry{name: "./etc-bastion/link", mode: 0o777, typeflag: tar.TypeSymlink}},
		{"hardlink", tarEntry{name: "./etc-bastion/link", mode: 0o600, typeflag: tar.TypeLink}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archive := filepath.Join(dir, "backup.tar.gz")
			writeTarGz(t, archive, []tarEntry{
				{name: "./db.sql", body: "select 1;\n", mode: 0o600},
				tc.entry,
			})
			if err := extractArchive(archive, t.TempDir()); err == nil {
				t.Fatalf("expected an error for %s", tc.name)
			}
		})
	}
}

func TestSaveStatePermissions(t *testing.T) {
	p := Paths{StateDir: t.TempDir()}
	if err := SaveState(p, State{LastDate: "2026-12-08", LastFile: "/tmp/x.tar.gz"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(statePath(p))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("state mode = %o, want 640", info.Mode().Perm())
	}
	if got := LoadState(p); got.LastDate != "2026-12-08" {
		t.Errorf("state roundtrip: %+v", got)
	}
}

func TestLockPermissions(t *testing.T) {
	p := Paths{StateDir: t.TempDir()}
	unlock, err := acquireLock(p)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(lockPath(p))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("lock mode = %o, want 640", info.Mode().Perm())
	}
	unlock()
	if _, err := os.Stat(lockPath(p)); !os.IsNotExist(err) {
		t.Errorf("lock not removed: %v", err)
	}
}

func TestExtractRealArchiveIfPresent(t *testing.T) {
	archive := os.Getenv("BASTION_TEST_BACKUP")
	if archive == "" {
		t.Skip("BASTION_TEST_BACKUP not set")
	}
	if !strings.HasSuffix(archive, ".tar.gz") {
		t.Fatalf("unexpected archive name %q", archive)
	}
	if err := extractArchive(archive, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
