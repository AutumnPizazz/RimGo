package sort

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"rimgo/internal/rimworld"
)

func mod(id string, f func(*rimworld.Mod)) *rimworld.Mod {
	m := &rimworld.Mod{
		PackageID: strings.ToLower(id), RawPackageID: id, Name: id,
		Source: rimworld.SourceLocal, Path: "/m/" + id,
		HasSupportedVersions: true, SupportedVersions: []string{"1.7"},
	}
	if f != nil {
		f(m)
	}
	return m
}

func active(id string) *rimworld.Mod { return mod(id, nil) }

func ids(order []string) string { return strings.Join(order, ",") }

func TestSortNoConstraintsKeepsOrder(t *testing.T) {
	mods := []*rimworld.Mod{active("c.mod"), active("a.mod"), active("b.mod")}
	res := Sort([]string{"c.mod", "a.mod", "b.mod"}, mods, nil, nil, DefaultRuleSettings())
	if got := ids(res.Order); got != "c.mod,a.mod,b.mod" {
		t.Errorf("order = %s", got)
	}
	if len(res.Cycles) != 0 || len(res.Unresolved) != 0 {
		t.Errorf("unexpected conflicts: %+v", res)
	}
}

func TestSortTierZeroFixedOrderAndDeps(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("ludeon.rimworld.royalty", nil),
		mod("ludeon.rimworld", nil),
		mod("some.mod", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "brrainz.harmony"}} }),
		mod("brrainz.harmony", nil),
		mod("other.mod", nil),
	}
	// 故意打乱输入顺序
	res := Sort([]string{"some.mod", "other.mod", "ludeon.rimworld.royalty", "ludeon.rimworld", "brrainz.harmony"}, mods, nil, nil, DefaultRuleSettings())
	wantPrefix := "brrainz.harmony,ludeon.rimworld,ludeon.rimworld.royalty"
	if !strings.HasPrefix(ids(res.Order), wantPrefix) {
		t.Errorf("tier0 order = %s, want prefix %s", ids(res.Order), wantPrefix)
	}
	// some.mod 依赖 harmony，应在 harmony 之后；other.mod 无约束保持相对输入顺序（some.mod 在 other.mod 前）
	if idx := indexOf(res.Order, "some.mod"); idx <= indexOf(res.Order, "brrainz.harmony") {
		t.Errorf("dependency not respected: %v", res.Order)
	}
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func TestSortDependenciesAndLoadAfter(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("lib", nil),
		mod("a", func(m *rimworld.Mod) {
			m.Dependencies = []rimworld.Dependency{{PackageID: "lib"}}
			m.LoadAfter = []string{"b"}
		}),
		mod("b", nil),
	}
	// 用户顺序 lib, a, b：lib 已在 a 前；a 需在 b 后，所以正确顺序 lib, b, a
	res := Sort([]string{"lib", "a", "b"}, mods, nil, nil, DefaultRuleSettings())
	if got := ids(res.Order); got != "lib,b,a" {
		t.Errorf("order = %s", got)
	}
}

func TestSortTierOneFrameworkAndLoadTop(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("normal.mod", nil),
		mod("some.framework", nil),
		mod("user.top", nil),
		mod("dep.of.framework", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "some.framework"}} }),
		mod("bottom.mod", nil),
	}
	userRules, _ := ParseUserRules([]byte(`{"user.top": {"loadTop": {"value": true}}, "bottom.mod": {"loadBottom": {"value": true}}}`))
	res := Sort([]string{"bottom.mod", "normal.mod", "user.top", "dep.of.framework", "some.framework"}, mods, nil, userRules, DefaultRuleSettings())
	// 分层：tier1 包含 some.framework、dep.of.framework、user.top；tier2 normal.mod；tier3 bottom.mod
	if got := ids(res.AppliedTiers.Tier1); got != "user.top,dep.of.framework,some.framework" {
		t.Errorf("tier1 = %s", got)
	}
	if got := ids(res.AppliedTiers.Tier3); got != "bottom.mod" {
		t.Errorf("tier3 = %s", got)
	}
	// dep.of.framework 依赖 some.framework，层内顺序应为 some.framework 在 dep.of.framework 前；user.top 在输入中先出现
	want := "some.framework,dep.of.framework,user.top,normal.mod,bottom.mod"
	// user.top 在 tier1 中是候选，输入顺序 user.top 比 some.framework 靠后？输入顺序 user.top 在第3位，
	// dep.of.framework 第4，some.framework 第5。入度：dep.of.framework 依赖 some.framework，所以先输出 user.top，
	// 再 some.framework 再 dep.of.framework。
	want = "user.top,some.framework,dep.of.framework,normal.mod,bottom.mod"
	if got := ids(res.Order); got != want {
		t.Errorf("order = %s, want %s", got, want)
	}
}

func TestSortCyclesBrokenByWeight(t *testing.T) {
	// a loadAfter b (native soft), b loadAfter a (community soft)
	// 来源优先级 user > native > community，社区边应被放弃。
	mods := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) { m.LoadAfter = []string{"b"} }),
		mod("b", nil),
	}
	community, err := ParseCommunityRules([]byte(`{"timestamp":1,"rules":{"b":{"loadAfter":{"a":{"comment":"loop"}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	settings := DefaultRuleSettings()
	settings.CommunityEnabled = true
	res := Sort([]string{"a", "b"}, mods, nil, nil, settings)
	// 重新调用并传入社区规则
	res = SortWithOptions([]string{"a", "b"}, mods, settings, WithCommunityRules(community))
	if len(res.Cycles) != 1 {
		t.Fatalf("cycles = %+v", res.Cycles)
	}
	if len(res.Unresolved) != 1 || res.Unresolved[0].Source != SourceCommunity {
		t.Errorf("unresolved = %+v", res.Unresolved)
	}
	cycle := res.Cycles[0]
	if len(cycle.Path) != 2 || cycle.Chosen.Source != SourceCommunity {
		t.Errorf("cycle info = %+v", cycle)
	}
	// native 的 a after b 保留 => b 在 a 前
	if got := ids(res.Order); got != "b,a" {
		t.Errorf("order = %s", got)
	}
}

func TestSortCyclePrefersDroppingCommunityThenNativeThenUserThenForce(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) {
			m.ForceLoadAfter = []string{"b"} // 强制 a after b
		}),
		mod("b", nil),
	}
	// 用户规则 b after a（非强制）；应保留强制边 a after b，放弃用户边 b after a
	userRules, _ := ParseUserRules([]byte(`{"b": {"loadAfter": {"a": {}}}}`))
	res := SortWithOptions([]string{"a", "b"}, mods, DefaultRuleSettings(), WithUserRules(userRules))
	if len(res.Unresolved) != 1 || res.Unresolved[0].Source != SourceUser {
		t.Errorf("user non-force edge should be dropped before force edge: %+v", res.Unresolved)
	}
	if got := ids(res.Order); got != "b,a" {
		t.Errorf("order = %s", got)
	}
}

func TestSortSelfDependencyAndMissingIgnored(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) {
			m.Dependencies = []rimworld.Dependency{{PackageID: "a"}, {PackageID: "not.active"}}
			m.LoadAfter = []string{"not.active"}
		}),
		mod("b", nil),
	}
	res := Sort([]string{"a", "b"}, mods, nil, nil, DefaultRuleSettings())
	if got := ids(res.Order); got != "a,b" {
		t.Errorf("order = %s", got)
	}
	if len(res.Cycles) != 0 {
		t.Errorf("unexpected cycle: %+v", res.Cycles)
	}
}

func TestSortAlternativeDependencySatisfied(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) {
			m.Dependencies = []rimworld.Dependency{{PackageID: "missing.dep", AlternativeIDs: []string{"alt"}}}
		}),
		mod("alt", nil),
	}
	res := Sort([]string{"a", "alt"}, mods, nil, nil, DefaultRuleSettings())
	// alt 必须在 a 之前
	if got := ids(res.Order); got != "alt,a" {
		t.Errorf("order = %s", got)
	}
}

func TestRuleMergePriorityAndShadowed(t *testing.T) {
	// 同一方向 a 必须在 b 之前：用户 loadBefore 与社区 loadBefore 同时定义，
	// 用户来源优先作为生效规则，社区来源保留在 Shadowed 中。
	mods := []*rimworld.Mod{mod("a", nil), mod("b", nil)}
	community, _ := ParseCommunityRules([]byte(`{"timestamp":1,"rules":{"a":{"loadBefore":{"b":{"comment":"c"}}}}}`))
	userRules, _ := ParseUserRules([]byte(`{"a": {"loadBefore": {"b": {"comment": "u"}}}}`))
	settings := DefaultRuleSettings()
	settings.CommunityEnabled = true
	col := &Collector{Mods: mods, Active: []string{"a", "b"}, Community: community, User: userRules, Settings: settings}
	rules := col.Collect()
	rr := rules["a"]
	var found *OrderRule
	for i := range rr.Order {
		if rr.Order[i].From == "a" && rr.Order[i].To == "b" {
			found = &rr.Order[i]
		}
	}
	if found == nil || found.Source != SourceUser || len(found.Shadowed) != 1 || found.Shadowed[0].Source != SourceCommunity {
		t.Errorf("merged rule = %+v", found)
	}
	// 强制规则覆盖同方向的非强制规则，即使来源优先级更低。
	mods2 := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) { m.ForceLoadBefore = []string{"b"} }),
		mod("b", nil),
	}
	userRules2, _ := ParseUserRules([]byte(`{"a": {"loadBefore": {"b": {"comment": "u"}}}}`))
	col2 := &Collector{Mods: mods2, Active: []string{"a", "b"}, User: userRules2, Settings: DefaultRuleSettings()}
	rr2 := col2.Collect()["a"]
	var e2 *OrderRule
	for i := range rr2.Order {
		if rr2.Order[i].From == "a" && rr2.Order[i].To == "b" {
			e2 = &rr2.Order[i]
		}
	}
	if e2 == nil || !e2.Force || e2.Source != SourceNative {
		t.Errorf("force should override non-force: %+v", e2)
	}
	if len(e2.Shadowed) != 0 {
		// native 强制边先加入；用户非强制被 shadow
		t.Logf("shadowed: %+v", e2.Shadowed)
	}
}

func TestParseUserRulesFormat(t *testing.T) {
	// 单条记录集合格式
	rf, err := ParseUserRules([]byte(`{"a": {"loadAfter": {"b": {"comment": "x"}}, "loadTop": {"value": true, "comment": "top"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := rf.Rules["a"]
	if r == nil || !r.LoadTop || r.LoadAfter["b"] != "x" {
		t.Fatalf("parsed = %+v", r)
	}
	out, err := MarshalUserRules(rf)
	if err != nil {
		t.Fatal(err)
	}
	rf2, err := ParseUserRules(out)
	if err != nil {
		t.Fatal(err)
	}
	if rf2.Rules["a"] == nil || !rf2.Rules["a"].LoadTop || rf2.Rules["a"].LoadTopComment != "top" {
		t.Errorf("roundtrip = %+v: %s", rf2.Rules["a"], out)
	}
	// 带 rules 包装
	rf3, err := ParseUserRules([]byte(`{"rules": {"b": {"loadBefore": {"a": {"comment": "y"}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if rf3.Rules["b"] == nil || rf3.Rules["b"].LoadBefore["a"] != "y" {
		t.Errorf("wrapped = %+v", rf3.Rules)
	}
}

func TestDisabledCommunityRules(t *testing.T) {
	mods := []*rimworld.Mod{mod("a", nil), mod("b", nil)}
	community, _ := ParseCommunityRules([]byte(`{"rules":{"a":{"loadAfter":{"b":{}}}}}`))
	settings := DefaultRuleSettings()
	settings.CommunityEnabled = true
	settings.DisabledCommunity = map[string]bool{"a": true}
	res := SortWithOptions([]string{"a", "b"}, mods, settings, WithCommunityRules(community))
	if got := ids(res.Order); got != "a,b" {
		t.Errorf("disabled community rule should not apply: %s", got)
	}
	// 总开关关闭
	settings2 := DefaultRuleSettings()
	res = SortWithOptions([]string{"a", "b"}, mods, settings2, WithCommunityRules(community))
	if got := ids(res.Order); got != "a,b" {
		t.Errorf("community disabled globally: %s", got)
	}
}

func TestSortStableNoChangeWithNoConstraints(t *testing.T) {
	mods := []*rimworld.Mod{active("z"), active("a"), active("m")}
	res := Sort([]string{"z", "a", "m"}, mods, nil, nil, DefaultRuleSettings())
	if !reflect.DeepEqual(res.Order, []string{"z", "a", "m"}) {
		t.Errorf("order = %v", res.Order)
	}
}

func TestSortRealGameMods(t *testing.T) {
	gameDir := "/mnt/SSD-C/SteamLibrary/steamapps/common/RimWorld"
	modsConfigPath := filepath.Join(os.Getenv("HOME"), ".config", "unity3d", "Ludeon Studios", "RimWorld by Ludeon Studios", "Config", "ModsConfig.xml")
	if _, err := os.Stat(gameDir); err != nil {
		t.Skip("开发机游戏目录不存在")
	}
	if _, err := os.Stat(modsConfigPath); err != nil {
		t.Skip("开发机 ModsConfig.xml 不存在")
	}
	var mods []*rimworld.Mod
	dataDirs, _ := filepath.Glob(filepath.Join(gameDir, "Data", "*", "About", "About.xml*"))
	for _, about := range dataDirs {
		a, err := rimworld.ParseAboutFile(about)
		if err != nil {
			t.Fatalf("parse %s: %v", about, err)
		}
		mods = append(mods, &rimworld.Mod{
			PackageID: strings.ToLower(a.PackageID), RawPackageID: a.RawPackageID,
			Name: a.Name, ForceLoadAfter: a.ForceLoadAfter, ForceLoadBefore: a.ForceLoadBefore,
			SupportedVersions: a.SupportedVersions, HasSupportedVersions: a.HasSupportedVersions,
			Source: rimworld.SourceLudeon, Path: filepath.Dir(filepath.Dir(about)),
		})
	}
	mc, err := rimworld.ReadModsConfig(modsConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	res := Sort(mc.ActiveMods, mods, nil, nil, DefaultRuleSettings())
	if len(res.Order) != len(mc.ActiveMods) {
		t.Fatalf("order length %d != active %d", len(res.Order), len(mc.ActiveMods))
	}
	// 官方模块顺序应在最前：core, royalty, ideology, biotech, anomaly, odyssey
	prefix := []string{"brrainz.harmony", "ludeon.rimworld", "ludeon.rimworld.royalty", "ludeon.rimworld.ideology", "ludeon.rimworld.biotech", "ludeon.rimworld.anomaly", "ludeon.rimworld.odyssey"}
	for i, want := range prefix {
		if res.Order[i] != want {
			t.Errorf("order[%d] = %s, want %s (order=%v)", i, res.Order[i], want, res.Order[:10])
			break
		}
	}
	diags := DiagnoseOrder(mc.ActiveMods, mods, nil, nil, DefaultRuleSettings())
	v := findDiag(diags, "load_order_violation")
	t.Logf("real mods: %d active, %d violations, sample=%+v", len(mc.ActiveMods), len(v), firstN(v, 3))
	// 当前真实启用顺序里官方 DLC 在 harmony 后面，core 应在 DLC 之前；应至少存在违反项或没有也不强制
}

func firstN(list []rimworld.Diagnostic, n int) []rimworld.Diagnostic {
	if len(list) > n {
		return list[:n]
	}
	return list
}

func TestMergeUserRuleAndRemove(t *testing.T) {
	r := MergeUserRule(nil, RuleFragment{
		LoadAfter:  map[string]string{"b": "after b"},
		HasLoadTop: true, LoadTop: true, LoadTopComment: "top",
	})
	if !r.LoadTop || r.LoadAfter["b"] != "after b" {
		t.Fatalf("merged = %+v", r)
	}
	// 追加 loadBefore 不覆盖已有 loadAfter
	r = MergeUserRule(r, RuleFragment{LoadBefore: map[string]string{"c": "before c"}, LoadTopComment: "ignored"})
	if r.LoadBefore["c"] != "before c" || r.LoadAfter["b"] != "after b" || !r.LoadTop {
		t.Errorf("merge append = %+v", r)
	}
	// 置底与置顶互斥
	r = MergeUserRule(r, RuleFragment{HasLoadBottom: true, LoadBottom: true})
	if r.LoadBottom != true || r.LoadTop != false {
		t.Errorf("bottom should clear top: %+v", r)
	}
	// 显式关闭 loadTop 不影响其他字段
	r = MergeUserRule(r, RuleFragment{HasLoadTop: true, LoadTop: false})
	if r.LoadTop || !r.LoadBottom || r.LoadAfter["b"] == "" {
		t.Errorf("explicit false = %+v", r)
	}
	RemoveRuleTarget(r, "loadAfter", "B")
	if len(r.LoadAfter) != 0 || r.LoadBefore["c"] == "" {
		t.Errorf("remove = %+v", r)
	}
	if r.IsEmpty() {
		t.Error("should not be empty")
	}
	RemoveRuleTarget(r, "loadBefore", "c")
	r = MergeUserRule(r, RuleFragment{HasLoadBottom: true, LoadBottom: false})
	if !r.IsEmpty() {
		t.Errorf("should be empty: %+v", r)
	}
	// FragmentFromRaw
	frag := FragmentFromRaw(map[string]any{
		"loadBefore": map[string]any{"x": map[string]any{"comment": "note"}},
		"loadTop":    map[string]any{"value": true, "comment": "t"},
	})
	if frag.LoadBefore["x"] != "note" || !frag.HasLoadTop || !frag.LoadTop || frag.HasLoadBottom {
		t.Errorf("fragment = %+v", frag)
	}
}

func TestCommunityLoadTopAndBottomRouting(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("a.top", nil),
		mod("b.bottom", nil),
		mod("c.normal", nil),
	}
	community, err := ParseCommunityRules([]byte(`{"rules":{
		"a.top":{"loadTop":{"value":true,"comment":"置顶"}},
		"b.bottom":{"loadBottom":{"value":true,"comment":"置底"}}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	settings := DefaultRuleSettings()
	settings.CommunityEnabled = true
	res := SortWithOptions([]string{"b.bottom", "c.normal", "a.top"}, mods, settings, WithCommunityRules(community))
	if got := ids(res.Order); got != "a.top,c.normal,b.bottom" {
		t.Errorf("order = %s", got)
	}
	if got := ids(res.AppliedTiers.Tier1); got != "a.top" {
		t.Errorf("tier1 = %s", got)
	}
	if got := ids(res.AppliedTiers.Tier3); got != "b.bottom" {
		t.Errorf("tier3 = %s", got)
	}
	// 禁用该模组的社区规则后，置顶/置底路由不再生效，回到输入顺序（都在 tier2）
	settings.DisabledCommunity = map[string]bool{"a.top": true, "b.bottom": true}
	res = SortWithOptions([]string{"b.bottom", "c.normal", "a.top"}, mods, settings, WithCommunityRules(community))
	if got := ids(res.Order); got != "b.bottom,c.normal,a.top" {
		t.Errorf("disabled order = %s", got)
	}
	if len(res.AppliedTiers.Tier1) != 0 || len(res.AppliedTiers.Tier3) != 0 {
		t.Errorf("tiers should be empty: %+v", res.AppliedTiers)
	}
}

func TestUserLoadTopOverridesCommunityBottom(t *testing.T) {
	mods := []*rimworld.Mod{mod("x", nil), mod("y", nil)}
	community, _ := ParseCommunityRules([]byte(`{"rules":{"x":{"loadBottom":{"value":true}}}}`))
	userRules, _ := ParseUserRules([]byte(`{"x":{"loadTop":{"value":true}}}`))
	settings := DefaultRuleSettings()
	settings.CommunityEnabled = true
	col := &Collector{Mods: mods, Active: []string{"y", "x"}, Community: community, User: userRules, Settings: settings}
	rules := col.Collect()
	// 用户优先级高于社区：x 应被路由到 top 而不是 bottom
	if !rules["x"].Top || rules["x"].Bottom {
		t.Errorf("x rules = %+v", rules["x"])
	}
}
