package sort

import (
	"testing"

	"rimgo/internal/rimworld"
)

func TestSortWithUnsupportedVersionStillParticipates(t *testing.T) {
	// supportedVersions 不含 1.7 的模组在诊断里标记不支持，但仍然参与排序。
	mods := []*rimworld.Mod{
		mod("old.mod", func(m *rimworld.Mod) {
			m.HasSupportedVersions = true
			m.SupportedVersions = []string{"1.5"}
			m.Dependencies = []rimworld.Dependency{{PackageID: "lib.mod"}}
		}),
		mod("lib.mod", nil),
	}
	res := Sort([]string{"old.mod", "lib.mod"}, mods, nil, nil, DefaultRuleSettings())
	if ids(res.Order) != "lib.mod,old.mod" {
		t.Errorf("order = %s", ids(res.Order))
	}
	diags := rimworld.DiagnoseStatic([]string{"old.mod", "lib.mod"}, mods)
	found := false
	for _, d := range diags {
		if d.Code == "unsupported_version" && d.Mods[0] == "old.mod" {
			found = true
			if d.Severity != rimworld.SeverityError {
				t.Errorf("1.5-only severity = %s", d.Severity)
			}
		}
	}
	if !found {
		t.Errorf("unsupported_version missing: %+v", diags)
	}
}
