package sort

import (
	"rimgo/internal/rimworld"
)

// TierZeroMods 是内置的第 0 层固定名单（来自 RimSort 的 KNOWN_TIER_ZERO_MODS）。
var TierZeroMods = map[string]bool{
	"zetrith.prepatcher":       true,
	"brrainz.harmony":          true,
	"brrainz.visualexceptions": true,
	"ludeon.rimworld":          true,
	"ludeon.rimworld.royalty":  true,
	"ludeon.rimworld.ideology": true,
	"ludeon.rimworld.biotech":  true,
	"ludeon.rimworld.anomaly":  true,
	"ludeon.rimworld.odyssey":  true,
}

// TierOneMods 是内置的第 1 层固定名单（来自 RimSort 的 KNOWN_TIER_ONE_MODS）。
var TierOneMods = map[string]bool{
	"adaptive.storage.framework":                true,
	"aoba.framework":                            true,
	"aoba.exosuit.framework":                    true,
	"ebsg.framework":                            true,
	"imranfish.xmlextensions":                   true,
	"thesepeople.ritualattachableoutcomes":      true,
	"ohno.asf.ab.local":                         true,
	"oskarpotocki.vanillafactionsexpanded.core": true,
	"owlchemist.cherrypicker":                   true,
	"redmattis.betterprerequisites":             true,
	"smashphil.vehicleframework":                true,
	"unlimitedhugs.hugslib":                     true,
	"vanillaexpanded.backgrounds":               true,
}

// TierZeroOrder 是官方模块在层内的固定顺序（硬约束）。
var TierZeroOrder = []string{
	"zetrith.prepatcher",
	"brrainz.harmony",
	"brrainz.visualexceptions",
	"ludeon.rimworld",
	"ludeon.rimworld.royalty",
	"ludeon.rimworld.ideology",
	"ludeon.rimworld.biotech",
	"ludeon.rimworld.anomaly",
	"ludeon.rimworld.odyssey",
}

// ResolvedRules 是一个模组合并后的规则视图。
type ResolvedRules struct {
	Order      []OrderRule   `json:"order,omitempty"`   // 所有生效边，from 必须在 to 之前
	Top        bool          `json:"top,omitempty"`     // 是否路由到第 1 层
	Bottom     bool          `json:"bottom,omitempty"`  // 是否路由到第 3 层
	TopRule    *PositionRule `json:"topRule,omitempty"` // 解释用
	BottomRule *PositionRule `json:"bottomRule,omitempty"`
}

// Collector 缓存规则与模组元数据，生成合并后的约束。
type Collector struct {
	Mods      []*rimworld.Mod
	Active    []string
	Community *RulesFile
	User      *RulesFile
	Settings  RuleSettings
}

func (c *Collector) activeMods() (map[string]*rimworld.Mod, []string) {
	resolved, _ := rimworld.ResolveActive(c.Mods, c.Active)
	ids := make([]string, 0, len(resolved))
	for id := range resolved {
		ids = append(ids, id)
	}
	return resolved, ids
}

// resolveDependencyTarget 返回启用的依赖目标；被 alternativePackageIds 满足时返回命中的那个。
func resolveDependencyTarget(dep rimworld.Dependency, active map[string]*rimworld.Mod) (string, bool) {
	key := normalizeID(dep.PackageID)
	if _, ok := active[key]; ok {
		return key, true
	}
	for _, alt := range dep.AlternativeIDs {
		ak := normalizeID(alt)
		if _, ok := active[ak]; ok {
			return ak, true
		}
	}
	return "", false
}

// mergeOrderRule 实现来源合并：强制规则覆盖非强制规则；同为强制或同为非强制时
// 按来源优先级取高者，被覆盖的来源保留在 Shadowed 中用于解释冲突。
func mergeOrderRule(existing *OrderRule, candidate OrderRule, priority func(SourceKind) int) *OrderRule {
	if existing == nil {
		r := candidate
		return &r
	}
	override := false
	if candidate.Force && !existing.Force {
		override = true
	} else if candidate.Force == existing.Force &&
		priority(candidate.Source) < priority(existing.Source) {
		override = true
	}
	if override {
		candidate.Shadowed = append([]RuleRef{{
			Kind: existing.Kind, Force: existing.Force, Source: existing.Source, Comment: existing.Comment,
		}}, existing.Shadowed...)
		return &candidate
	}
	existing.Shadowed = append(existing.Shadowed, RuleRef{
		Kind: candidate.Kind, Force: candidate.Force, Source: candidate.Source, Comment: candidate.Comment,
	})
	return existing
}

// Collect 合并原生、用户、社区规则，返回每个启用模组的生效规则。
func (c *Collector) Collect() map[string]*ResolvedRules {
	settings := c.Settings
	if !settings.CommunityEnabled {
		// 关闭时仍允许调用方显式传入 priority；这里仅忽略社区规则来源。
	}
	active, _ := c.activeMods()
	prio := settings.PriorityOf
	out := map[string]*ResolvedRules{}
	for id := range active {
		out[id] = &ResolvedRules{}
	}

	// 每个模组的合并视图：key 为 from|to 的唯一规则。
	type edgeKey struct{ from, to string }
	edges := map[edgeKey]*OrderRule{}
	positions := map[string]*PositionRule{}

	// 同一方向（from 必须在 to 之前）的规则按来源合并：强制覆盖非强制，
	// 同为强制或同为非强制时按来源优先级取高者，被覆盖来源保留在 Shadowed 中。
	// 两个相反方向的规则形成环，由排序阶段的加权破环处理。
	addEdge := func(rule OrderRule) {
		if rule.From == "" || rule.To == "" || rule.From == rule.To {
			return
		}
		if _, ok := out[rule.From]; !ok {
			return
		}
		if _, ok := out[rule.To]; !ok {
			return
		}
		k := edgeKey{rule.From, rule.To}
		edges[k] = mergeOrderRule(edges[k], rule, prio)
	}
	addPosition := func(id string, pos *PositionRule) {
		if _, ok := out[id]; !ok || pos == nil {
			return
		}
		cur := positions[id]
		if cur == nil || prio(pos.Source) < prio(cur.Source) {
			positions[id] = pos
		}
	}

	ids := make([]string, 0, len(out))
	for id := range out {
		ids = append(ids, id)
	}

	// 1. 原生规则
	for _, id := range ids {
		m := active[id]
		for _, dep := range m.Dependencies {
			target, ok := resolveDependencyTarget(dep, active)
			if !ok {
				continue
			}
			addEdge(OrderRule{From: target, To: id, Kind: "dependency", Force: true, Source: SourceNative})
		}
		for _, t := range m.LoadAfter {
			tk := normalizeID(t)
			if _, ok := active[tk]; ok {
				addEdge(OrderRule{From: tk, To: id, Kind: "loadAfter", Force: false, Source: SourceNative})
			}
		}
		for _, t := range m.LoadBefore {
			tk := normalizeID(t)
			if _, ok := active[tk]; ok {
				addEdge(OrderRule{From: id, To: tk, Kind: "loadBefore", Force: false, Source: SourceNative})
			}
		}
		for _, t := range m.ForceLoadAfter {
			tk := normalizeID(t)
			if _, ok := active[tk]; ok {
				addEdge(OrderRule{From: tk, To: id, Kind: "forceLoadAfter", Force: true, Source: SourceNative})
			}
		}
		for _, t := range m.ForceLoadBefore {
			tk := normalizeID(t)
			if _, ok := active[tk]; ok {
				addEdge(OrderRule{From: id, To: tk, Kind: "forceLoadBefore", Force: true, Source: SourceNative})
			}
		}
	}

	// 2. 用户规则
	if c.User != nil {
		for _, id := range ids {
			r := c.User.Rules[id]
			if r == nil {
				continue
			}
			for t, comment := range r.LoadAfter {
				tk := normalizeID(t)
				if _, ok := active[tk]; ok {
					addEdge(OrderRule{From: tk, To: id, Kind: "user.loadAfter", Force: false, Source: SourceUser, Comment: comment})
				}
			}
			for t, comment := range r.LoadBefore {
				tk := normalizeID(t)
				if _, ok := active[tk]; ok {
					addEdge(OrderRule{From: id, To: tk, Kind: "user.loadBefore", Force: false, Source: SourceUser, Comment: comment})
				}
			}
			if r.LoadTop {
				addPosition(id, &PositionRule{Position: "top", Source: SourceUser, Comment: r.LoadTopComment})
			}
			if r.LoadBottom {
				addPosition(id, &PositionRule{Position: "bottom", Source: SourceUser, Comment: r.LoadBottomComment})
			}
		}
	}

	// 3. 社区规则（全部为软约束）
	if c.Community != nil && settings.CommunityEnabled {
		for _, id := range ids {
			if settings.DisabledCommunity[id] {
				continue
			}
			r := c.Community.Rules[id]
			if r == nil {
				continue
			}
			for t, comment := range r.LoadAfter {
				tk := normalizeID(t)
				if _, ok := active[tk]; ok {
					addEdge(OrderRule{From: tk, To: id, Kind: "community.loadAfter", Force: false, Source: SourceCommunity, Comment: comment})
				}
			}
			for t, comment := range r.LoadBefore {
				tk := normalizeID(t)
				if _, ok := active[tk]; ok {
					addEdge(OrderRule{From: id, To: tk, Kind: "community.loadBefore", Force: false, Source: SourceCommunity, Comment: comment})
				}
			}
			if r.LoadTop {
				addPosition(id, &PositionRule{Position: "top", Source: SourceCommunity, Comment: r.LoadTopComment})
			}
			if r.LoadBottom {
				addPosition(id, &PositionRule{Position: "bottom", Source: SourceCommunity, Comment: r.LoadBottomComment})
			}
		}
	}

	for _, rule := range edges {
		rr := out[rule.From]
		if rr != nil {
			rr.Order = append(rr.Order, *rule)
		}
	}
	for id, pos := range positions {
		rr := out[id]
		if rr == nil {
			continue
		}
		if pos.Position == "top" {
			rr.Top = true
			rr.TopRule = pos
		} else {
			rr.Bottom = true
			rr.BottomRule = pos
		}
	}
	return out
}
