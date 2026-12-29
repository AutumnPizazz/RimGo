package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func TestWindowsAtomicWriteFailures(t *testing.T) {
	replaceErr := errors.New("替换被拒绝")
	restoreErr := errors.New("恢复被拒绝")
	for _, tt := range []struct {
		name        string
		existing    bool
		failAt      int
		failRestore bool
		wantText    string
	}{
		{name: "新建"},
		{name: "覆盖", existing: true},
		{name: "新建失败", failAt: 1},
		{name: "目标被占用", existing: true, failAt: 1, wantText: "无法替换目标文件"},
		{name: "替换失败后恢复", existing: true, failAt: 2, wantText: "已恢复原文件"},
		{name: "回滚失败保留原文件", existing: true, failAt: 2, failRestore: true, wantText: "原文件保留在"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "ModsConfig.xml")
			if tt.existing {
				if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			var preserved string
			rename := func(from, to string) error {
				calls++
				if calls == tt.failAt {
					return replaceErr
				}
				if tt.failRestore && calls == 3 {
					return restoreErr
				}
				if from == path {
					preserved = to
				}
				return os.Rename(from, to)
			}
			err := atomicWriteFileWithRename(path, []byte("new"), 0o644, "windows", rename)
			if tt.failAt == 0 {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, replaceErr) {
				t.Fatalf("err = %v, want replacement error", err)
			}
			if tt.wantText != "" && !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("err = %v, want %q", err, tt.wantText)
			}
			wantPath, wantContent := path, "new"
			if tt.failRestore {
				if !errors.Is(err, restoreErr) || !strings.Contains(err.Error(), preserved) || strings.Contains(err.Error(), "已恢复") {
					t.Errorf("rollback error must report both failures and recovery path: %v", err)
				}
				wantPath, wantContent = preserved, "original"
			} else if tt.failAt != 0 && tt.existing {
				wantContent = "original"
			} else if tt.failAt != 0 {
				wantPath = ""
			}
			if wantPath != "" {
				got, err := os.ReadFile(wantPath)
				if err != nil || string(got) != wantContent {
					t.Fatalf("content at %s = %q, %v; want %q", wantPath, got, err, wantContent)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			wantCount := 0
			if wantPath != "" {
				wantCount = 1
			}
			if len(entries) != wantCount {
				t.Fatalf("leftover files: %v", entries)
			}
			for _, entry := range entries {
				if entry.Name() != filepath.Base(wantPath) {
					t.Errorf("unexpected file: %s", entry.Name())
				}
			}
		})
	}
}
