package sort

import (
	"sort"
)

// Tiers 是把启用的模组按来源文档分成四层的结果。
type Tiers struct {
	Tier0 []string // 内置固定名单（硬约束）+ 递归依赖
	Tier1 []string // 内置第 1 层名单、loadTop、框架模糊判定 + 递归依赖
	Tier2 []string
	Tier3 []string // loadBottom + 递归依赖
}

// AssignTiers 将启用的模组分层。
// 第 0 层是硬约束；第 1 层和第 3 层按软约束路由，优先级：第 0 层 > 第 3 层 > 第 1 层。
func AssignTiers(activeIDs []string, rules map[string]*ResolvedRules) Tiers {
	active := map[string]bool{}
	var base []string // 按规范化 ID 去重，保留首次出现顺序
	for _, raw := range activeIDs {
		key := normalizeID(raw)
		if key == "" || active[key] {
			continue
		}
		active[key] = true
		base = append(base, key)
	}

	// 依赖图（用于第 0 层递归依赖和第 1 层递归依赖）。
	deps := map[string]map[string]bool{}
	revDeps := map[string]map[string]bool{}
	for _, id := range base {
		rr := rules[id]
		if rr == nil {
			continue
		}
		for _, rule := range rr.Order {
			if rule.Kind != "dependency" {
				continue
			}
			// from=依赖目标, to=依赖者：目标必须在依赖者之前。
			if !active[rule.From] || !active[rule.To] {
				continue
			}
			if deps[rule.To] == nil {
				deps[rule.To] = map[string]bool{}
			}
			deps[rule.To][rule.From] = true
			if revDeps[rule.From] == nil {
				revDeps[rule.From] = map[string]bool{}
			}
			revDeps[rule.From][rule.To] = true
		}
	}

	expandDeps := func(seeds map[string]bool) map[string]bool {
		out := map[string]bool{}
		stack := make([]string, 0, len(seeds))
		for id := range seeds {
			if active[id] && !out[id] {
				out[id] = true
				stack = append(stack, id)
			}
		}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for dep := range deps[cur] {
				if active[dep] && !out[dep] {
					out[dep] = true
					stack = append(stack, dep)
				}
			}
		}
		return out
	}

	tier0 := map[string]bool{}
	for id := range active {
		if TierZeroMods[id] {
			tier0[id] = true
		}
	}
	tier0 = expandDeps(tier0)

	tier1Seeds := map[string]bool{}
	for id := range active {
		if TierOneMods[id] || isFrameworkName(id) {
			tier1Seeds[id] = true
		}
		if rr := rules[id]; rr != nil && rr.Top {
			tier1Seeds[id] = true
		}
	}
	tier1 := expandDeps(tier1Seeds)

	tier3Seeds := map[string]bool{}
	for id := range active {
		if rr := rules[id]; rr != nil && rr.Bottom {
			tier3Seeds[id] = true
		}
	}
	// 第 3 层：带 loadBottom 的模组，以及反向递归依赖它们的模组（依赖方必须在被依赖方之后，
	// 被依赖方在最后时依赖方也要跟着置底），再并入这些模组的递归依赖。
	tier3 := map[string]bool{}
	if len(tier3Seeds) > 0 {
		stack := make([]string, 0, len(tier3Seeds))
		for id := range tier3Seeds {
			if active[id] && !tier3[id] {
				tier3[id] = true
				stack = append(stack, id)
			}
		}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for rd := range revDeps[cur] {
				if active[rd] && !tier3[rd] {
					tier3[rd] = true
					stack = append(stack, rd)
				}
			}
		}
		tier3 = expandDeps(tier3)
	}

	t := Tiers{}
	for _, id := range base {
		switch {
		case tier0[id]:
			t.Tier0 = append(t.Tier0, id)
		case tier3[id]:
			t.Tier3 = append(t.Tier3, id)
		case tier1[id]:
			t.Tier1 = append(t.Tier1, id)
		default:
			t.Tier2 = append(t.Tier2, id)
		}
	}
	sort.Strings(t.Tier2) // 稳定输出，排序算法内部再按用户顺序
	return t
}
