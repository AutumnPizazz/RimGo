package sort

import (
	"fmt"
	"sort"
	"strings"

	"rimgo/internal/rimworld"
)

// DiagnoseOrder 检查当前启用顺序违反的约束，并返回诊断项。
// 硬约束（依赖、forceLoad*、第 0 层固定顺序）违反报错，软约束违反报警告。
func DiagnoseOrder(activeIDs []string, mods []*rimworld.Mod, community, user *RulesFile, settings RuleSettings) []rimworld.Diagnostic {
	var opts []Option
	if community != nil {
		opts = append(opts, WithCommunityRules(community))
	}
	if user != nil {
		opts = append(opts, WithUserRules(user))
	}
	return DiagnoseOrderWithOptions(activeIDs, mods, settings, opts...)
}

// DiagnoseOrderWithOptions 是 DiagnoseOrder 的可选配置版本。
func DiagnoseOrderWithOptions(activeIDs []string, mods []*rimworld.Mod, settings RuleSettings, opts ...Option) []rimworld.Diagnostic {
	cfg := &sortConfig{}
	for _, o := range opts {
		o(cfg)
	}
	col := &Collector{Mods: mods, Active: activeIDs, Community: cfg.community, User: cfg.user, Settings: settings}
	rules := col.Collect()

	pos := map[string]int{}
	var order []string
	for _, raw := range activeIDs {
		key := normalizeID(raw)
		if key == "" {
			continue
		}
		if _, ok := pos[key]; ok {
			continue
		}
		pos[key] = len(order)
		order = append(order, key)
	}

	// 补齐第 0 层固定顺序边，用于检查。
	ruleList := make([]OrderRule, 0)
	for _, id := range order {
		if rr := rules[id]; rr != nil {
			ruleList = append(ruleList, rr.Order...)
		}
	}
	for i := 0; i < len(TierZeroOrder); i++ {
		for j := i + 1; j < len(TierZeroOrder); j++ {
			from, to := TierZeroOrder[i], TierZeroOrder[j]
			if _, ok := pos[from]; !ok {
				continue
			}
			if _, ok := pos[to]; !ok {
				continue
			}
			ruleList = append(ruleList, OrderRule{From: from, To: to, Kind: "tier0", Force: true, Source: SourceNative})
		}
	}

	// 同一方向只保留权重最高的规则用于违反检查，但每条被违反的来源都报告。
	type key struct{ from, to string }
	byEdge := map[key][]OrderRule{}
	for _, r := range ruleList {
		if _, ok := pos[r.From]; !ok {
			continue
		}
		if _, ok := pos[r.To]; !ok {
			continue
		}
		k := key{r.From, r.To}
		byEdge[k] = append(byEdge[k], r)
	}
	keys := make([]key, 0, len(byEdge))
	for k := range byEdge {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].from != keys[j].from {
			return keys[i].from < keys[j].from
		}
		return keys[i].to < keys[j].to
	})

	var diags []rimworld.Diagnostic
	for _, k := range keys {
		// 违反：from 在 to 之后。
		if pos[k.from] <= pos[k.to] {
			continue
		}
		// 取权重最高的规则作为代表，其余作为被覆盖来源。
		rs := byEdge[k]
		sort.SliceStable(rs, func(i, j int) bool {
			wi, wj := weightOf(settings, rs[i]), weightOf(settings, rs[j])
			if wi != wj {
				return wi > wj
			}
			return settings.PriorityOf(rs[i].Source) < settings.PriorityOf(rs[j].Source)
		})
		rep := rs[0]
		sev := rimworld.SeverityWarning
		if rep.Force {
			sev = rimworld.SeverityError
		}
		source := string(rep.Source) + ":" + rep.Kind
		detail := describeRule(rep)
		if len(rs) > 1 {
			var extras []string
			for _, r := range rs[1:] {
				extras = append(extras, describeRule(r))
			}
			detail += "；被覆盖来源: " + strings.Join(extras, ", ")
		}
		diags = append(diags, rimworld.Diagnostic{
			Code:     "load_order_violation",
			Severity: sev,
			Mods:     []string{k.from, k.to},
			Message:  fmt.Sprintf("%s 必须在 %s 之前加载", k.from, k.to),
			Detail:   detail,
			Source:   source,
		})
	}

	// 环与无法满足的硬约束
	res := SortWithOptions(activeIDs, mods, settings, opts...)
	for _, cyc := range res.Cycles {
		// 只有环上全是硬约束（最高权重的强制边也可能被放弃）时才属于无法满足的硬约束冲突；
		// 其余软约束形成的环已被加权破环处理，被放弃的软边由上面的顺序违反诊断提示。
		if !cyc.Chosen.Force {
			continue
		}
		var parts []string
		for _, r := range cyc.Rules {
			parts = append(parts, fmt.Sprintf("%s -> %s (%s:%s)", r.From, r.To, r.Source, r.Kind))
		}
		diags = append(diags, rimworld.Diagnostic{
			Code:     "unresolvable_order",
			Severity: rimworld.SeverityError,
			Mods:     append([]string(nil), cyc.Path...),
			Message:  fmt.Sprintf("顺序约束形成循环：%s", strings.Join(cyc.Path, " -> ")+" -> "+cyc.Path[0]),
			Detail:   "环上被放弃的边: " + cyc.Chosen.From + " -> " + cyc.Chosen.To + "（" + string(cyc.Chosen.Source) + ":" + cyc.Chosen.Kind + "）；环: " + strings.Join(parts, "; "),
			Source:   string(cyc.Chosen.Source) + ":" + cyc.Chosen.Kind,
		})
	}
	return diags
}

func describeRule(r OrderRule) string {
	s := string(r.Source) + ":" + r.Kind
	if r.Force {
		s = "强制 " + s
	}
	if r.Comment != "" {
		s += "（" + r.Comment + "）"
	}
	return s
}
