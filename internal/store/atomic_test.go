package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicWritePreservesAndCreates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.xml")
	// 新建文件
	if err := atomicWriteFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "one" {
		t.Fatalf("content = %q", got)
	}
	// 覆盖已有文件，保留原权限
	os.Chmod(path, 0o600)
	if err := atomicWriteFile(path, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if string(got) != "two" {
		t.Fatalf("content = %q", got)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("perm = %o", st.Mode().Perm())
	}
	// 不留临时文件
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "target.xml" {
			t.Errorf("leftover file: %s", e.Name())
		}
	}
}
