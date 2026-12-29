package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// atomicWriteFile 写临时文件到同目录，fsync 后原子重命名覆盖。
// 文件权限沿用原文件（若存在），否则使用传入的 perm。
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	return atomicWriteFileWithRename(path, data, perm, runtime.GOOS, os.Rename)
}

// atomicWriteFileWithRename 允许在 Linux 测试 Windows 的替换及回滚失败，不修改全局状态。
func atomicWriteFileWithRename(path string, data []byte, perm os.FileMode, platform string, rename func(string, string) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if st, err := os.Stat(path); err == nil {
		perm = st.Mode().Perm()
	}
	tmp, err := tempName(path)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if platform == "windows" {
		// Windows 上覆盖已存在文件走保守路径：先备份原文件为临时名，再替换，失败时恢复。
		if _, err := os.Stat(path); err == nil {
			bak, berr := tempName(path + ".bak")
			if berr != nil {
				return berr
			}
			if err := rename(path, bak); err != nil {
				return fmt.Errorf("无法替换目标文件: %w", err)
			}
			if err := rename(tmp, path); err != nil {
				if restoreErr := rename(bak, path); restoreErr != nil {
					return fmt.Errorf("写入新文件失败: %w；恢复原文件也失败: %w；原文件保留在 %s", err, restoreErr, bak)
				}
				return fmt.Errorf("写入新文件失败，已恢复原文件: %w", err)
			}
			_ = os.Remove(bak)
			cleanup = false
			return nil
		}
	}
	if err := rename(tmp, path); err != nil {
		return err
	}
	cleanup = false
	syncDir(dir)
	return nil
}

func tempName(path string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp-"+hex.EncodeToString(b[:])), nil
}

func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}
