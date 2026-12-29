package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"rimgo/internal/rimworld"
)

var (
	// ErrGameRunning 游戏正在运行，拒绝写入。
	ErrGameRunning = errors.New("RimWorld 正在运行，请先退出游戏再写入")
	// ErrNeedConfirm 需要用户明确确认后才能继续（官方内容校验失败、检测不确定或需新建 ModsConfig.xml）。
	ErrNeedConfirm = errors.New("需要用户确认后才能写入")
)

// ConfirmReason 是 ErrNeedConfirm 的具体原因，供接口层区分要确认什么。
type ConfirmReason string

const (
	ConfirmProcessUncertain  ConfirmReason = "process_uncertain"  // 无法确认游戏是否运行
	ConfirmOfficialMissing   ConfirmReason = "official_missing"   // 官方内容识别不全
	ConfirmConfigMissing     ConfirmReason = "config_missing"     // ModsConfig.xml 不存在，需新建
	ConfirmConfigUnparseable ConfirmReason = "config_unparseable" // 现有 ModsConfig.xml 无法解析
)

// ConfirmError 携带需要确认的具体原因。
type ConfirmError struct {
	Reason  ConfirmReason
	Message string
}

func (e *ConfirmError) Error() string { return e.Message }
func (e *ConfirmError) Unwrap() error { return ErrNeedConfirm }

func needConfirm(reason ConfirmReason, msg string) error {
	return &ConfirmError{Reason: reason, Message: msg}
}

// WriteMu 是进程内的写入互斥锁，同一时间只允许一个写入操作。
var WriteMu sync.Mutex

// OfficialCheckResult 是保存前官方内容校验的结果。
type OfficialCheckResult struct {
	OK      bool     `json:"ok"`
	Missing []string `json:"missing,omitempty"` // 缺失的官方内容 packageId
	Detail  string   `json:"detail,omitempty"`
	// ConfigMissing 表示 ModsConfig.xml 不存在，需要确认新建。
	ConfigMissing bool `json:"configMissing,omitempty"`
}

// SaveRequest 描述一次写回 ModsConfig.xml 的请求。
type SaveRequest struct {
	App             AppPaths
	ModsConfigPath  string
	GameVersion     string
	Active          []string
	KnownExpansions []string
	Mods            []*rimworld.Mod
	// Reason 记录备份原因，默认 before-save。
	Reason string
	// ConfirmOfficial 表示用户已在官方内容校验失败/配置缺失时确认“仍然保存”。
	ConfirmOfficial bool
	// ConfirmProcessUncertain 表示用户已确认无法确认游戏是否运行仍要保存。
	ConfirmProcessUncertain bool
	// Process 可注入的进程检测器。
	Process *ProcessDetector
	// KeepBackups 覆盖配置中的备份保留份数（<=0 用默认 30）。
	KeepBackups int
	// ValidateActive 在进程、官方内容和配置解析检查后、备份前校验目标列表。
	// 调用方可在此返回诊断错误；不得在回调中再次调用存储写入流程。
	ValidateActive func() error
}

// SaveOutcome 是保存结果。
type SaveOutcome struct {
	// Written 表示写入已完成。
	Written bool
	// Backup 是写入前生成的备份（原文件不存在时为 nil）。
	Backup *Backup `json:"backup,omitempty"`
	// OfficialCheck 是官方内容校验结果。
	OfficialCheck OfficialCheckResult `json:"officialCheck"`
	// ProcessUncertain 表示检测游戏进程失败。
	ProcessUncertain bool `json:"processUncertain,omitempty"`
}

// SaveModsConfig 按 docs/05-safe-writes.md 的流程写回 ModsConfig.xml：
//  1. 检查游戏是否运行；
//  2. 官方内容校验与存在性检查（必要时要求确认）；
//  3. 读取并解析现有配置，只替换 activeMods；
//  4. 原样备份；
//  5. 原子写入并回读校验。
func SaveModsConfig(req SaveRequest) (*SaveOutcome, error) {
	WriteMu.Lock()
	defer WriteMu.Unlock()

	out := &SaveOutcome{}
	if req.ModsConfigPath == "" {
		return out, errors.New("缺少 ModsConfig.xml 路径")
	}

	// 1. 游戏运行检测
	proc := CheckGameProcess(req.Process)
	if proc.Running {
		return out, ErrGameRunning
	}
	if proc.Uncertain {
		out.ProcessUncertain = true
		if !req.ConfirmProcessUncertain {
			return out, needConfirm(ConfirmProcessUncertain, proc.Detail)
		}
	}

	// 2. 官方内容校验
	check := CheckOfficialContent(req.ModsConfigPath, req.Active, req.Mods)
	out.OfficialCheck = check
	exists := fileExists(req.ModsConfigPath)
	if !exists {
		if !req.ConfirmOfficial {
			return out, needConfirm(ConfirmConfigMissing, "ModsConfig.xml 不存在，确认后将新建")
		}
	} else if !check.OK && !req.ConfirmOfficial {
		return out, needConfirm(ConfirmOfficialMissing, check.Detail)
	}

	// 3. 读取并解析现有配置
	var mc *rimworld.ModsConfig
	if exists {
		current, err := rimworld.ReadModsConfig(req.ModsConfigPath)
		if err != nil {
			if !req.ConfirmOfficial {
				return out, needConfirm(ConfirmConfigUnparseable, "现有 ModsConfig.xml 无法解析："+err.Error())
			}
			// 用户确认仍然保存时，以当前文件内容为基底尽可能保留，无法解析则新建结构。
			mc = rimworld.NewModsConfig(req.GameVersion, nil, nil)
			mc.ActiveModsPresent = false
		} else {
			mc = current
		}
	} else {
		mc = rimworld.NewModsConfig(req.GameVersion, nil, req.KnownExpansions)
	}

	var rendered []byte
	if exists && mc.Root != nil && mc.Version != "" {
		rendered = mc.RenderActive(req.Active)
	} else {
		version := mc.Version
		if version == "" {
			version = req.GameVersion
		}
		mc.Version = version
		rendered = mc.RenderNew(req.Active, req.KnownExpansions)
	}

	if req.ValidateActive != nil {
		if err := req.ValidateActive(); err != nil {
			return out, err
		}
	}

	// 4. 备份原文件
	if exists {
		reason := req.Reason
		if reason == "" {
			reason = ReasonBeforeSave
		}
		backup, err := BackupFullPath(req.App, req.ModsConfigPath, reason)
		if err != nil {
			return out, fmt.Errorf("备份 ModsConfig.xml 失败，未写入: %w", err)
		}
		out.Backup = backup
	}

	// 5. 原子写入
	if err := atomicWriteFile(req.ModsConfigPath, rendered, 0o644); err != nil {
		return out, fmt.Errorf("写入 ModsConfig.xml 失败: %w", err)
	}

	// 写入完成后校验：重新读回，确认能解析且 activeMods 与目标一致
	written, err := rimworld.ReadModsConfig(req.ModsConfigPath)
	if err != nil {
		return out, fmt.Errorf("写入后校验失败（备份位置：%s）：%v", backupLocation(out.Backup), err)
	}
	if !activeMatches(written.ActiveMods, req.Active) {
		return out, fmt.Errorf("写入后校验失败：activeMods 与目标不一致（备份位置：%s）", backupLocation(out.Backup))
	}
	out.Written = true
	if _, err := PruneBackups(req.App, req.KeepBackups); err != nil {
		// 备份清理失败不影响已完成的写入，稍后仍会按保留份数清理。
		_ = err
	}
	return out, nil
}

func backupLocation(b *Backup) string {
	if b == nil {
		return "无（原文件不存在）"
	}
	return b.Path
}

func activeMatches(written, want []string) bool {
	var w, t []string
	for _, id := range written {
		id = strings.TrimSpace(id)
		if id != "" {
			w = append(w, strings.ToLower(id))
		}
	}
	for _, id := range want {
		id = strings.TrimSpace(id)
		if id != "" {
			t = append(t, strings.ToLower(id))
		}
	}
	if len(w) != len(t) {
		return false
	}
	for i := range w {
		if w[i] != t[i] {
			return false
		}
	}
	return true
}

// CheckOfficialContent 校验配置的游戏 Data/ 下能识别 Core 和当前启用的官方 DLC。
// 本地或工坊里同 packageId 的模组不能替代官方内容。
func CheckOfficialContent(modsConfigPath string, active []string, mods []*rimworld.Mod) OfficialCheckResult {
	officialMods := map[string]bool{}
	anyLudeon := false
	for _, m := range mods {
		if m == nil || m.Source != rimworld.SourceLudeon {
			continue
		}
		anyLudeon = true
		if m.PackageID != "" {
			officialMods[strings.ToLower(m.PackageID)] = true
		}
	}

	// 已启用的官方 DLC（来自 activeMods 里以 ludeon.rimworld 开头的 ID）
	activeSet := map[string]bool{}
	for _, id := range active {
		activeSet[strings.ToLower(strings.TrimSpace(id))] = true
	}
	var missing []string
	// Core 必须可识别
	if !officialMods["ludeon.rimworld"] {
		missing = append(missing, "ludeon.rimworld")
	}
	// 当前 ModsConfig.xml 里已启用的官方 DLC 必须可识别
	knownActive := map[string]bool{}
	for id := range activeSet {
		if strings.HasPrefix(id, "ludeon.rimworld") {
			knownActive[id] = true
		}
	}
	if mc, err := rimworld.ReadModsConfig(modsConfigPath); err == nil {
		for _, id := range mc.ActiveMods {
			if strings.HasPrefix(strings.ToLower(id), "ludeon.rimworld") {
				knownActive[strings.ToLower(id)] = true
			}
		}
	}
	for id := range knownActive {
		if id == "ludeon.rimworld" {
			continue
		}
		if !officialMods[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		sortStrings(missing)
		detail := "官方内容识别不全，缺失：" + strings.Join(missing, ", ")
		if !anyLudeon {
			detail = "配置的游戏 Data/ 下没有识别到任何官方模块"
		}
		return OfficialCheckResult{OK: false, Missing: missing, Detail: detail}
	}
	res := OfficialCheckResult{OK: true}
	if !fileExists(modsConfigPath) {
		res.ConfigMissing = true
		res.OK = false
		res.Detail = "ModsConfig.xml 不存在，确认后将新建"
		return res
	}
	return res
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

func sortStrings(in []string) {
	for i := 1; i < len(in); i++ {
		for j := i; j > 0 && in[j] < in[j-1]; j-- {
			in[j], in[j-1] = in[j-1], in[j]
		}
	}
}

// RestoreBackup 从备份恢复整个 ModsConfig.xml：先检查游戏未运行，再备份当前文件，再原子写入备份内容。
func RestoreBackup(req SaveRequest, backupName string) (*SaveOutcome, error) {
	WriteMu.Lock()
	defer WriteMu.Unlock()
	out := &SaveOutcome{}
	if backupName == "" || strings.ContainsAny(backupName, `/\`) || backupName != filepath.Base(backupName) {
		return out, fmt.Errorf("非法备份文件名: %s", backupName)
	}
	src := filepath.Join(req.App.BackupsDir(), backupName)
	data, err := os.ReadFile(src)
	if err != nil {
		return out, err
	}
	// 备份必须是可解析的 ModsConfig
	parsed, err := rimworld.ParseModsConfig(data)
	if err != nil {
		return out, fmt.Errorf("备份文件无法解析: %w", err)
	}
	proc := CheckGameProcess(req.Process)
	if proc.Running {
		return out, ErrGameRunning
	}
	if proc.Uncertain {
		out.ProcessUncertain = true
		if !req.ConfirmProcessUncertain {
			return out, needConfirm(ConfirmProcessUncertain, proc.Detail)
		}
	}
	if fileExists(req.ModsConfigPath) {
		backup, err := BackupFullPath(req.App, req.ModsConfigPath, ReasonBeforeRestore)
		if err != nil {
			return out, fmt.Errorf("备份当前 ModsConfig.xml 失败，未恢复: %w", err)
		}
		out.Backup = backup
	}
	if err := atomicWriteFile(req.ModsConfigPath, data, 0o644); err != nil {
		return out, fmt.Errorf("恢复 ModsConfig.xml 失败: %w", err)
	}
	written, err := rimworld.ReadModsConfig(req.ModsConfigPath)
	if err != nil {
		return out, fmt.Errorf("恢复后校验失败：%v", err)
	}
	if !activeMatches(written.ActiveMods, parsed.ActiveMods) {
		return out, errors.New("恢复后校验失败：activeMods 与备份不一致")
	}
	out.Written = true
	return out, nil
}
