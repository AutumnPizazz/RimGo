package sort

import (
	"strings"
	"testing"

	"rimgo/internal/rimworld"
)

func findDiag(diags []rimworld.Diagnostic, code string) []rimworld.Diagnostic {
	var out []rimworld.Diagnostic
	for _, d := range diags {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

func TestDiagnoseOrderViolations(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) { m.LoadAfter = []string{"b"} }), // 软约束：b 在 a 前
		mod("b", nil),
		mod("c", func(m *rimworld.Mod) { m.Dependencies = []rimworld.Dependency{{PackageID: "d"}} }), // 硬依赖：d 在 c 前
		mod("d", nil),
	}
	// 当前顺序 a,b,c,d：a 在 b 前违反软约束；c 在 d 前违反硬约束
	diags := DiagnoseOrder([]string{"a", "b", "c", "d"}, mods, nil, nil, DefaultRuleSettings())
	violations := findDiag(diags, "load_order_violation")
	if len(violations) != 2 {
		t.Fatalf("violations = %+v", violations)
	}
	byPair := map[string]rimworld.Diagnostic{}
	for _, v := range violations {
		byPair[strings.Join(v.Mods, "->")] = v
	}
	if d, ok := byPair["b->a"]; !ok || d.Severity != rimworld.SeverityWarning {
		t.Errorf("soft violation = %+v", d)
	}
	if d, ok := byPair["d->c"]; !ok || d.Severity != rimworld.SeverityError {
		t.Errorf("hard violation = %+v", d)
	}
	// 正确顺序无违反
	diags = DiagnoseOrder([]string{"b", "a", "d", "c"}, mods, nil, nil, DefaultRuleSettings())
	if v := findDiag(diags, "load_order_violation"); len(v) != 0 {
		t.Errorf("unexpected violations: %+v", v)
	}
}

func TestDiagnoseOrderTierZeroViolation(t *testing.T) {
	mods := []*rimworld.Mod{mod("ludeon.rimworld.royalty", nil), mod("ludeon.rimworld", nil)}
	diags := DiagnoseOrder([]string{"ludeon.rimworld.royalty", "ludeon.rimworld"}, mods, nil, nil, DefaultRuleSettings())
	if v := findDiag(diags, "load_order_violation"); len(v) == 0 {
		t.Fatal("expected tier0 violation")
	} else if v[0].Severity != rimworld.SeverityError {
		t.Errorf("tier0 violation should be error: %+v", v[0])
	}
}

func TestDiagnoseOrderCycleUnresolvable(t *testing.T) {
	mods := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) { m.ForceLoadAfter = []string{"b"} }),
		mod("b", func(m *rimworld.Mod) { m.ForceLoadAfter = []string{"a"} }),
	}
	diags := DiagnoseOrder([]string{"a", "b"}, mods, nil, nil, DefaultRuleSettings())
	u := findDiag(diags, "unresolvable_order")
	if len(u) == 0 {
		t.Fatal("expected unresolvable_order")
	}
	if !strings.Contains(u[0].Detail, "a -> b") && !strings.Contains(u[0].Detail, "b -> a") {
		t.Errorf("detail should list edges: %+v", u[0])
	}
}

func TestDiagnoseSoftCycleNoUnresolvableOrder(t *testing.T) {
	// 只有软约束形成环：应通过加权破环处理，不作为硬约束冲突报告。
	mods := []*rimworld.Mod{
		mod("a", func(m *rimworld.Mod) { m.LoadAfter = []string{"b"} }),
		mod("b", func(m *rimworld.Mod) { m.LoadAfter = []string{"a"} }),
	}
	diags := DiagnoseOrder([]string{"a", "b"}, mods, nil, nil, DefaultRuleSettings())
	if u := findDiag(diags, "unresolvable_order"); len(u) != 0 {
		t.Errorf("soft cycle should not be unresolvable_order: %+v", u)
	}
	// 当前顺序必然违反其中一条软约束
	if v := findDiag(diags, "load_order_violation"); len(v) == 0 {
		t.Error("expected load_order_violation for soft cycle")
	}
}
