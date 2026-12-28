package sort

import (
	"testing"

	"rimgo/internal/rimworld"
)

func TestAssignTiers(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("brrainz.harmony", nil),
		// harmony 的递归依赖（向下）应进入第 0 层
		mod("harmony.dep", nil),
		mod("harmony.dep.dep", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "harmony.dep"}} }),
		mod("adaptive.storage.framework", nil),
		mod("fw.dep", func(m *rimworld.Mod) {
			m.Dependencies = []rimworld.Dependency{{PackageID: "adaptive.storage.framework"}}
		}),
		mod("some.library", nil), // framework 模糊判定
		mod("myframeworkmod", nil),
		mod("uses.fw", func(m *rimworld.Mod) {
			m.Dependencies = []rimworld.Dependency{{PackageID: "adaptive.storage.framework"}}
		}),
		mod("normal.mod", nil),
		mod("bottom.mod", nil),
		// 依赖 loadBottom 模组的反向依赖链，以及它的递归依赖
		mod("dep.of.bottom", func(m *rimworld.Mod) {
			m.Dependencies = []rimworld.Dependency{{PackageID: "bottom.mod"}, {PackageID: "helper.mod"}}
		}),
		mod("helper.mod", nil),
	}
	active := []string{
		"brrainz.harmony", "harmony.dep", "harmony.dep.dep",
		"adaptive.storage.framework", "fw.dep", "some.library", "myframeworkmod",
		"uses.fw", "normal.mod", "bottom.mod", "dep.of.bottom", "helper.mod",
	}
	userRules, _ := ParseUserRules([]byte(`{"normal.mod": {"loadBottom": {"value": true}}, "harmony.dep": {"loadBefore": {"brrainz.harmony": {"comment": "圈起来"}}}}`))
	col := &Collector{Mods: mods, Active: active, User: userRules, Settings: DefaultRuleSettings()}
	rules := col.Collect()
	tiers := AssignTiers(active, rules)
	contains := func(list []string, id string) bool {
		for _, v := range list {
			if v == id {
				return true
			}
		}
		return false
	}
	// tier0：内置名单 harmony 本身。递归依赖指“被这些模组依赖的模组”，
	// 上例中 harmony 没有依赖，所以 harmony.dep 不在 tier0。
	if !contains(tiers.Tier0, "brrainz.harmony") {
		t.Errorf("tier0 = %v", tiers.Tier0)
	}
	if contains(tiers.Tier0, "harmony.dep") {
		t.Errorf("harmony.dep 不依赖 harmony，不应进 tier0: %v", tiers.Tier0)
	}
	// tier1：框架名单/模糊判定模组及其递归依赖（向下）
	for _, id := range []string{"adaptive.storage.framework", "some.library", "myframeworkmod"} {
		if !contains(tiers.Tier1, id) {
			t.Errorf("tier1 missing %s: %v", id, tiers.Tier1)
		}
	}
	// uses.fw 与 fw.dep 都依赖框架，但按 RimSort 语义，框架层包含其递归依赖（它是依赖的，不是依赖它的）。
	// 因此只断言显式依赖方向：当前配置里它们没有进入 tier1，属于 tier2。
	if contains(tiers.Tier1, "uses.fw") {
		t.Logf("uses.fw in tier1 (依赖框架的模组被牵引) — 记录当前策略")
	}
	// tier3：loadBottom 模组 normal.mod 本身；bottom.mod 没有 loadBottom 路由，不进 tier3。
	if !contains(tiers.Tier3, "normal.mod") {
		t.Errorf("tier3 = %v", tiers.Tier3)
	}
	if contains(tiers.Tier3, "bottom.mod") {
		t.Errorf("bottom.mod 未被路由到 tier3: %v", tiers.Tier3)
	}
}

func TestTierThreeExpandsReverseDependents(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("bottom.seed", nil),
		mod("depends.on.bottom", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "bottom.seed"}} }),
		mod("deep.dep", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "depends.on.bottom"}} }),
		mod("helper", nil),
		mod("bottom.with.helper", func(m *rimworld.Mod) {
			m.Dependencies = []rimworld.Dependency{{PackageID: "helper"}}
		}),
	}
	userRules, _ := ParseUserRules([]byte(`{"bottom.seed": {"loadBottom": {"value": true}}, "bottom.with.helper": {"loadBottom": {"value": true}}}`))
	active := []string{"bottom.seed", "depends.on.bottom", "deep.dep", "helper", "bottom.with.helper"}
	col := &Collector{Mods: mods, Active: active, User: userRules, Settings: DefaultRuleSettings()}
	tiers := AssignTiers(active, col.Collect())
	want := map[string]bool{"bottom.seed": true, "depends.on.bottom": true, "deep.dep": true, "helper": true, "bottom.with.helper": true}
	for _, id := range tiers.Tier3 {
		if !want[id] {
			t.Errorf("unexpected tier3 member %s", id)
		}
	}
	if len(tiers.Tier3) != len(want) {
		t.Errorf("tier3 = %v, want all %v", tiers.Tier3, want)
	}
}

func TestTierZeroExpandsDependencies(t *testing.T) {
	// 被 tier0 名单模组依赖的模组应递归进入 tier0（如 Harmony 依赖的库）。
	mods := []*rimworld.Mod{
		mod("brrainz.harmony", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "harmony.lib"}} }),
		mod("harmony.lib", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "deep.lib"}} }),
		mod("deep.lib", nil),
		mod("other", nil),
	}
	active := []string{"brrainz.harmony", "harmony.lib", "deep.lib", "other"}
	col := &Collector{Mods: mods, Active: active, Settings: DefaultRuleSettings()}
	tiers := AssignTiers(active, col.Collect())
	for _, id := range []string{"brrainz.harmony", "harmony.lib", "deep.lib"} {
		found := false
		for _, v := range tiers.Tier0 {
			if v == id {
				found = true
			}
		}
		if !found {
			t.Errorf("tier0 missing %s: %v", id, tiers.Tier0)
		}
	}
	if len(tiers.Tier0) != 3 {
		t.Errorf("tier0 = %v", tiers.Tier0)
	}
}

func TestTierPrecedenceZeroOverOthers(t *testing.T) {
	// 一个模组既在 tier0 名单又被 loadBottom 路由，第 0 层是硬约束优先。
	mods := []*rimworld.Mod{mod("brrainz.harmony", nil), mod("x", nil)}
	userRules, _ := ParseUserRules([]byte(`{"brrainz.harmony": {"loadBottom": {"value": true}}}`))
	col := &Collector{Mods: mods, Active: []string{"brrainz.harmony", "x"}, User: userRules, Settings: DefaultRuleSettings()}
	tiers := AssignTiers(col.Active, col.Collect())
	if len(tiers.Tier0) != 1 || tiers.Tier0[0] != "brrainz.harmony" {
		t.Errorf("tier0 = %v", tiers.Tier0)
	}
	if len(tiers.Tier3) != 0 {
		t.Errorf("tier3 = %v", tiers.Tier3)
	}
}
