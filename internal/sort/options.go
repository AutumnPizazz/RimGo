package sort

import "strings"

// PriorityOf 返回来源优先级序号，默认 user(0)、native(1)、community(2)。
func (s RuleSettings) PriorityOf(kind SourceKind) int {
	if len(s.Priority) == 0 {
		switch kind {
		case SourceUser:
			return 0
		case SourceNative:
			return 1
		case SourceCommunity:
			return 2
		}
		return 3
	}
	for i, p := range s.Priority {
		if p == kind {
			return i
		}
	}
	return len(s.Priority)
}

// EdgeWeight 按文档规则给约束边赋权：
// (10 - 优先级序号) * 1000，强制规则（依赖、forceLoad*、第 0 层固定顺序）再加 1,000,000。
func (s RuleSettings) EdgeWeight(rule OrderRule) int64 {
	w := int64(10-s.PriorityOf(rule.Source)) * 1000
	if rule.Force {
		w += 1000000
	}
	return w
}

// weightRule 返回用于破环的权重。
func weightOf(s RuleSettings, rule OrderRule) int64 { return s.EdgeWeight(rule) }

// isFrameworkName 实现 RimCrow 的框架模糊判定：包名含 framework / .lib / library。
func isFrameworkName(pkg string) bool {
	pkg = strings.ToLower(pkg)
	return strings.Contains(pkg, "framework") || strings.Contains(pkg, ".lib") || strings.Contains(pkg, "library")
}
