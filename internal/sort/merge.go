package sort

// RuleFragment 是写入用户规则时的片段，保留字段是否出现的信息，便于合并时区分
// “未提供 loadTop” 和 “显式设为 false”。
type RuleFragment struct {
	LoadAfter         map[string]string
	LoadBefore        map[string]string
	IncompatibleWith  map[string]string
	HasLoadTop        bool
	LoadTop           bool
	LoadTopComment    string
	HasLoadBottom     bool
	LoadBottom        bool
	LoadBottomComment string
}

// MergeUserRule 把片段合并到已有的单模组规则上，返回合并后的规则。
// 片段里非空的列表与已有项合并（同名项用片段注释覆盖）；出现 loadTop/loadBottom
// 字段时用其值覆盖对应开关（置顶与置底互斥）。
func MergeUserRule(dst *ModRules, frag RuleFragment) *ModRules {
	if dst == nil {
		dst = &ModRules{}
	}
	if dst.LoadAfter == nil {
		dst.LoadAfter = map[string]string{}
	}
	if dst.LoadBefore == nil {
		dst.LoadBefore = map[string]string{}
	}
	if dst.IncompatibleWith == nil {
		dst.IncompatibleWith = map[string]string{}
	}
	for k, v := range frag.LoadAfter {
		dst.LoadAfter[normalizeID(k)] = v
	}
	for k, v := range frag.LoadBefore {
		dst.LoadBefore[normalizeID(k)] = v
	}
	for k, v := range frag.IncompatibleWith {
		dst.IncompatibleWith[normalizeID(k)] = v
	}
	if frag.HasLoadTop {
		dst.LoadTop = frag.LoadTop
		dst.LoadTopComment = frag.LoadTopComment
		if frag.LoadTop {
			dst.LoadBottom = false
			dst.LoadBottomComment = ""
		}
	}
	if frag.HasLoadBottom {
		dst.LoadBottom = frag.LoadBottom
		dst.LoadBottomComment = frag.LoadBottomComment
		if frag.LoadBottom {
			dst.LoadTop = false
			dst.LoadTopComment = ""
		}
	}
	return dst
}

// RemoveRuleTarget 从规则里移除某个方向的目标。
func RemoveRuleTarget(r *ModRules, field, target string) {
	if r == nil {
		return
	}
	target = normalizeID(target)
	switch field {
	case "loadAfter":
		delete(r.LoadAfter, target)
	case "loadBefore":
		delete(r.LoadBefore, target)
	case "incompatibleWith":
		delete(r.IncompatibleWith, target)
	}
}

// IsEmpty 判断规则是否已没有任何内容（可整体删除）。
func (r *ModRules) IsEmpty() bool {
	if r == nil {
		return true
	}
	return len(r.LoadAfter) == 0 && len(r.LoadBefore) == 0 && len(r.IncompatibleWith) == 0 && !r.LoadTop && !r.LoadBottom
}

// FragmentFromRaw 把请求里的原始规则对象转成片段（供 API 层使用）。
func FragmentFromRaw(raw map[string]any) RuleFragment {
	frag := RuleFragment{
		LoadAfter:        map[string]string{},
		LoadBefore:       map[string]string{},
		IncompatibleWith: map[string]string{},
	}
	commentOf := func(v any) string {
		if m, ok := v.(map[string]any); ok {
			if c, ok := m["comment"].(string); ok {
				return c
			}
		}
		return ""
	}
	collect := func(key string, dst map[string]string) {
		m, ok := raw[key].(map[string]any)
		if !ok {
			return
		}
		for k, v := range m {
			dst[k] = commentOf(v)
		}
	}
	collect("loadAfter", frag.LoadAfter)
	collect("loadBefore", frag.LoadBefore)
	collect("incompatibleWith", frag.IncompatibleWith)
	if v, ok := raw["loadTop"].(map[string]any); ok {
		frag.HasLoadTop = true
		frag.LoadTop, _ = v["value"].(bool)
		frag.LoadTopComment, _ = v["comment"].(string)
	}
	if v, ok := raw["loadBottom"].(map[string]any); ok {
		frag.HasLoadBottom = true
		frag.LoadBottom, _ = v["value"].(bool)
		frag.LoadBottomComment, _ = v["comment"].(string)
	}
	return frag
}
