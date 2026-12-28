// Package sort 实现约束收集、分层、优先级拓扑排序、冲突与环诊断。
package sort

import (
	"encoding/json"
	"os"
	"strings"

	"rimgo/internal/rimworld"
)

// SourceKind 是规则来源类型。
type SourceKind string

const (
	SourceUser      SourceKind = "user"
	SourceNative    SourceKind = "native"
	SourceCommunity SourceKind = "community"
)

// OrderRule 是一条“from 必须在 to 之前”的合并后规则。
type OrderRule struct {
	From     string     `json:"from"`
	To       string     `json:"to"`
	Kind     string     `json:"kind"` // dependency / forceLoadAfter / forceLoadBefore / loadAfter / loadBefore / user
	Force    bool       `json:"force"`
	Source   SourceKind `json:"source"`
	Comment  string     `json:"comment,omitempty"`
	Shadowed []RuleRef  `json:"shadowed,omitempty"`
}

// RuleRef 记录被更高优先级覆盖的规则来源，用于冲突解释。
type RuleRef struct {
	Kind    string     `json:"kind"`
	Force   bool       `json:"force"`
	Source  SourceKind `json:"source"`
	Comment string     `json:"comment,omitempty"`
}

// PositionRule 是 loadTop / loadBottom 的位置路由规则。
type PositionRule struct {
	Position string     `json:"position"` // top / bottom
	Source   SourceKind `json:"source"`
	Comment  string     `json:"comment,omitempty"`
}

// ModRules 是从外部 JSON（用户规则或社区规则）解析出的单个模组规则。
type ModRules struct {
	LoadAfter         map[string]string `json:"-"`
	LoadBefore        map[string]string `json:"-"`
	LoadTop           bool              `json:"-"`
	LoadBottom        bool              `json:"-"`
	LoadTopComment    string            `json:"-"`
	LoadBottomComment string            `json:"-"`
	IncompatibleWith  map[string]string `json:"-"`
}

// rawRule 匹配 RimSort communityRules.json 的单条规则结构。
type rawRule struct {
	LoadAfter        map[string]rawComment `json:"loadAfter"`
	LoadBefore       map[string]rawComment `json:"loadBefore"`
	LoadTop          rawBool               `json:"loadTop"`
	LoadBottom       rawBool               `json:"loadBottom"`
	IncompatibleWith map[string]rawComment `json:"incompatibleWith"`
}

// toRule 把原始 JSON 规则转成内部结构。
func (rr rawRule) toRule() *ModRules {
	out := &ModRules{
		LoadAfter:         map[string]string{},
		LoadBefore:        map[string]string{},
		IncompatibleWith:  map[string]string{},
		LoadTop:           rr.LoadTop.Value,
		LoadBottom:        rr.LoadBottom.Value,
		LoadTopComment:    rr.LoadTop.Comment,
		LoadBottomComment: rr.LoadBottom.Comment,
	}
	for k, v := range rr.LoadAfter {
		out.LoadAfter[normalizeID(k)] = v.Comment
	}
	for k, v := range rr.LoadBefore {
		out.LoadBefore[normalizeID(k)] = v.Comment
	}
	for k, v := range rr.IncompatibleWith {
		out.IncompatibleWith[normalizeID(k)] = v.Comment
	}
	return out
}

type rawComment struct {
	Name    string `json:"name"`
	Comment string `json:"comment"`
}

type rawBool struct {
	Value   bool   `json:"value"`
	Comment string `json:"comment"`
}

// RulesFile 是解析后的规则集合，按 packageId 小写索引。
type RulesFile struct {
	Rules map[string]*ModRules `json:"-"`
}

func normalizeID(s string) string {
	return rimworld.NormalizeID(s)
}

// ParseCommunityRules 解析 RimSort communityRules.json 格式：
// {"timestamp":..., "rules": {"pkg": {...}}}。
func ParseCommunityRules(data []byte) (*RulesFile, error) {
	var doc struct {
		Timestamp int                `json:"timestamp"`
		Rules     map[string]rawRule `json:"rules"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	rf := &RulesFile{Rules: map[string]*ModRules{}}
	for k, v := range doc.Rules {
		rf.Rules[normalizeID(k)] = v.toRule()
	}
	return rf, nil
}

// ParseUserRules 解析 rules/user.json：
// 既接受按 packageId 直接索引的单条记录集合，也接受带 rules 外层包装的格式。
func ParseUserRules(data []byte) (*RulesFile, error) {
	trimmed := strings.TrimSpace(string(data))
	rf := &RulesFile{Rules: map[string]*ModRules{}}
	if trimmed == "" {
		return rf, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return nil, err
	}
	// 带 rules 外层包装
	if _, ok := doc["rules"]; ok && len(doc) <= 2 {
		return ParseCommunityRules(data)
	}
	for k, raw := range doc {
		var rr rawRule
		if err := json.Unmarshal(raw, &rr); err != nil {
			// 忽略未知结构，例如 timestamp
			continue
		}
		rf.Rules[normalizeID(k)] = rr.toRule()
	}
	return rf, nil
}

// LoadCommunityRulesFile 读取并解析社区规则缓存文件。
func LoadCommunityRulesFile(path string) (*RulesFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseCommunityRules(data)
}

// LoadUserRulesFile 读取并解析用户规则文件；不存在时返回空集合。
func LoadUserRulesFile(path string) (*RulesFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &RulesFile{Rules: map[string]*ModRules{}}, nil
		}
		return nil, err
	}
	return ParseUserRules(data)
}

// MarshalUserRules 按单条记录结构写出用户规则 JSON（按 packageId 小写索引）。
func MarshalUserRules(rf *RulesFile) ([]byte, error) {
	out := map[string]rawRule{}
	if rf != nil {
		for k, r := range rf.Rules {
			rr := rawRule{
				LoadAfter:        map[string]rawComment{},
				LoadBefore:       map[string]rawComment{},
				IncompatibleWith: map[string]rawComment{},
			}
			for t, c := range r.LoadAfter {
				rr.LoadAfter[t] = rawComment{Comment: c}
			}
			for t, c := range r.LoadBefore {
				rr.LoadBefore[t] = rawComment{Comment: c}
			}
			for t, c := range r.IncompatibleWith {
				rr.IncompatibleWith[t] = rawComment{Comment: c}
			}
			rr.LoadTop = rawBool{Value: r.LoadTop, Comment: r.LoadTopComment}
			rr.LoadBottom = rawBool{Value: r.LoadBottom, Comment: r.LoadBottomComment}
			out[normalizeID(k)] = rr
		}
	}
	return json.MarshalIndent(out, "", "  ")
}

// RuleSettings 控制规则来源的开关与优先级。
type RuleSettings struct {
	CommunityEnabled  bool
	DisabledCommunity map[string]bool // 按模组（小写 packageId）禁用社区规则
	// Priority 是来源优先级顺序，索引越小优先级越高；默认 user, native, community。
	Priority []SourceKind
}

// DefaultRuleSettings 返回默认设置：社区规则关闭（未下载时也安全），优先级 user > native > community。
func DefaultRuleSettings() RuleSettings {
	return RuleSettings{
		CommunityEnabled:  false,
		DisabledCommunity: map[string]bool{},
		Priority:          []SourceKind{SourceUser, SourceNative, SourceCommunity},
	}
}
