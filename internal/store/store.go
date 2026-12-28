// Package store 负责应用配置、配置方案、备份记录与安全写入 ModsConfig.xml。
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// AppPaths 是应用数据目录结构。
type AppPaths struct {
	DataDir string
}

func (p AppPaths) ConfigFile() string    { return filepath.Join(p.DataDir, "config.json") }
func (p AppPaths) ProfilesDir() string   { return filepath.Join(p.DataDir, "profiles") }
func (p AppPaths) UserRulesFile() string { return filepath.Join(p.DataDir, "rules", "user.json") }
func (p AppPaths) BackupsDir() string    { return filepath.Join(p.DataDir, "backups") }
func (p AppPaths) CacheDir() string      { return filepath.Join(p.DataDir, "cache") }
func (p AppPaths) ModsCacheFile() string { return filepath.Join(p.DataDir, "cache", "mods.json") }
func (p AppPaths) CommunityRulesFile() string {
	return filepath.Join(p.DataDir, "cache", "communityRules.json")
}

// DefaultDataDir 返回 os.UserConfigDir()/rimgo。
func DefaultDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		if home, herr := os.UserHomeDir(); herr == nil {
			base = filepath.Join(home, ".config")
		}
	}
	return filepath.Join(base, "rimgo")
}

// Config 是应用配置，后续升级只加字段不删字段。
type Config struct {
	// Paths 是路径设置（可手动修正）。
	Paths PathsConfig `json:"paths"`
	// LastPort 记录上次使用的端口，只用于显示，不在下次启动复用。
	LastPort int `json:"lastPort,omitempty"`
	// Language 是界面语言，默认 zh-CN。
	Language string `json:"language"`
	// LastProfile 是上次打开的方案 ID。
	LastProfile string `json:"lastProfile,omitempty"`
	// FirstRunDone 表示已完成首次启动设置。
	FirstRunDone bool `json:"firstRunDone"`
	// CommunityRulesEnabled 是社区规则总开关。
	CommunityRulesEnabled bool `json:"communityRulesEnabled"`
	// DisabledCommunityMods 是按模组禁用的社区规则。
	DisabledCommunityMods []string `json:"disabledCommunityMods,omitempty"`
	// RuleSourcePriority 是规则来源优先级顺序，默认 user, native, community。
	RuleSourcePriority []string `json:"ruleSourcePriority,omitempty"`
	// BackupsToKeep 是备份保留份数，默认 30。
	BackupsToKeep int `json:"backupsToKeep,omitempty"`
	// PathSources 记录每个路径的命中来源说明。
	PathSources map[string]string `json:"pathSources,omitempty"`
	// WorkshopDirs 是工坊目录列表。
	WorkshopDirs []string `json:"workshopDirs,omitempty"`
	// ManualPaths 标记哪些路径是用户手动填写的。
	ManualPaths map[string]bool `json:"manualPaths,omitempty"`
}

// PathsConfig 是可配置的游戏侧路径。
type PathsConfig struct {
	GameDir      string `json:"gameDir,omitempty"`
	LocalModsDir string `json:"localModsDir,omitempty"`
	UserDataDir  string `json:"userDataDir,omitempty"`
}

// DefaultConfig 返回默认应用配置（社区规则默认关闭）。
func DefaultConfig() *Config {
	return &Config{
		Language:           "zh-CN",
		BackupsToKeep:      30,
		RuleSourcePriority: []string{"user", "native", "community"},
		PathSources:        map[string]string{},
		ManualPaths:        map[string]bool{},
	}
}

// LoadConfig 读取应用配置；不存在时返回默认配置和 found=false。
func LoadConfig(path string) (*Config, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), false, nil
		}
		return nil, false, err
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, true, err
	}
	if cfg.Language == "" {
		cfg.Language = "zh-CN"
	}
	if cfg.BackupsToKeep <= 0 {
		cfg.BackupsToKeep = 30
	}
	if len(cfg.RuleSourcePriority) == 0 {
		cfg.RuleSourcePriority = []string{"user", "native", "community"}
	}
	if cfg.PathSources == nil {
		cfg.PathSources = map[string]string{}
	}
	if cfg.ManualPaths == nil {
		cfg.ManualPaths = map[string]bool{}
	}
	return cfg, true, nil
}

// SaveConfig 原子写入应用配置。
func SaveConfig(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(path, data, 0o644)
}

// ModsConfigPath 返回用户数据目录下的 ModsConfig.xml 路径。
func ModsConfigPath(userDataDir string) string {
	return filepath.Join(userDataDir, "Config", "ModsConfig.xml")
}

func cleanID(id string) string { return strings.ToLower(strings.TrimSpace(id)) }
