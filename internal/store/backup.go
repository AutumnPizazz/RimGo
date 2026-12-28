package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Backup 描述一份 ModsConfig.xml 备份。
type Backup struct {
	// Name 是备份目录中的文件名。
	Name string `json:"name"`
	// Path 是完整路径。
	Path string `json:"path"`
	// Time 是备份时间（从文件名解析，失败时取文件 mtime）。
	Time time.Time `json:"time"`
	// Reason 是写入原因，如 before-save、before-restore。
	Reason string `json:"reason"`
	// Size 是文件字节数。
	Size int64 `json:"size"`
}

// 备份原因常量。
const (
	ReasonBeforeSave    = "before-save"
	ReasonBeforeRestore = "before-restore"
)

// BackupFullPath 把 ModsConfig.xml 原样复制到备份目录，文件名带时间和操作原因。
func BackupFullPath(app AppPaths, sourcePath, reason string) (*Backup, error) {
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(app.BackupsDir(), 0o755); err != nil {
		return nil, err
	}
	now := time.Now()
	base := fmt.Sprintf("%s-%s.xml", now.Format("20060102-150405.000"), sanitizeReason(reason))
	target := filepath.Join(app.BackupsDir(), base)
	for i := 1; ; i++ {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			break
		}
		target = filepath.Join(app.BackupsDir(), fmt.Sprintf("%s-%s-%d.xml", now.Format("20060102-150405.000"), sanitizeReason(reason), i))
	}
	// 备份保留原文件权限
	perm := os.FileMode(0o644)
	if st, err := os.Stat(sourcePath); err == nil {
		perm = st.Mode().Perm()
	}
	if err := atomicWriteFile(target, data, perm); err != nil {
		return nil, err
	}
	return &Backup{Name: filepath.Base(target), Path: target, Time: now, Reason: reason, Size: int64(len(data))}, nil
}

func sanitizeReason(reason string) string {
	var b strings.Builder
	for _, r := range reason {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "backup"
	}
	return b.String()
}

// ListBackups 列出备份目录中的所有备份，按时间从新到旧排序。
func ListBackups(app AppPaths) ([]Backup, error) {
	entries, err := os.ReadDir(app.BackupsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Backup
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".xml") {
			continue
		}
		full := filepath.Join(app.BackupsDir(), e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		b := Backup{Name: e.Name(), Path: full, Size: info.Size()}
		b.Time, b.Reason = parseBackupName(e.Name(), info.ModTime())
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.After(out[j].Time)
		}
		return out[i].Name > out[j].Name
	})
	return out, nil
}

// parseBackupName 解析 <时间>-<原因>.xml 文件名。
func parseBackupName(name string, fallback time.Time) (time.Time, string) {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	parts := strings.SplitN(stem, "-", 3)
	if len(parts) < 3 {
		return fallback, "unknown"
	}
	ts := parts[0] + "-" + parts[1]
	t, err := time.ParseInLocation("20060102-150405.000", ts, time.Local)
	if err != nil {
		return fallback, "unknown"
	}
	reason := parts[2]
	// 同名冲突时补充的 -N 后缀
	if idx := strings.LastIndex(reason, "-"); idx > 0 {
		suffix := reason[idx+1:]
		if isAllDigits(suffix) {
			reason = reason[:idx]
		}
	}
	return t, reason
}

// PruneBackups 只保留最近 keep 份备份，返回被删除的备份。
func PruneBackups(app AppPaths, keep int) ([]Backup, error) {
	if keep <= 0 {
		keep = 30
	}
	backups, err := ListBackups(app)
	if err != nil {
		return nil, err
	}
	if len(backups) <= keep {
		return nil, nil
	}
	var removed []Backup
	for _, b := range backups[keep:] {
		if err := os.Remove(b.Path); err == nil {
			removed = append(removed, b)
		} else if !os.IsNotExist(err) {
			return removed, err
		}
	}
	return removed, nil
}

// DeleteBackup 删除单个备份文件。
func DeleteBackup(app AppPaths, name string) error {
	// 只允许删除备份目录下的直接文件名，避免路径穿越。
	if name == "" || strings.ContainsAny(name, `/\`) || name != filepath.Base(name) {
		return fmt.Errorf("非法备份文件名: %s", name)
	}
	return os.Remove(filepath.Join(app.BackupsDir(), name))
}

func randomSuffix() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
