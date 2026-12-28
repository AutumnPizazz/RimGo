package rimworld

import (
	"strings"
	"testing"
)

func mkMod(id string, src ModSource, f func(*Mod)) *Mod {
	m := &Mod{PackageID: strings.ToLower(id), RawPackageID: id, Name: id, Source: src, Path: "/m/" + id}
	if f != nil {
		f(m)
	}
	return m
}

func findDiag(diags []Diagnostic, code string, mods ...string) *Diagnostic {
	for i := range diags {
		if diags[i].Code != code {
			continue
		}
		if len(mods) == 0 {
			return &diags[i]
		}
		ok := true
		for _, want := range mods {
			found := false
			for _, got := range diags[i].Mods {
				if strings.EqualFold(got, want) {
					found = true
					break
				}
			}
			if !found {
				ok = false
				break
			}
		}
		if ok {
			return &diags[i]
		}
	}
	return nil
}

func TestDiagnoseStatic(t *testing.T) {
	mods := []*Mod{
		mkMod("a.base", SourceLocal, func(m *Mod) {
			m.HasSupportedVersions = true
			m.SupportedVersions = []string{"1.7"}
		}),
		mkMod("a.dep", SourceLocal, func(m *Mod) {
			m.HasSupportedVersions = true
			m.SupportedVersions = []string{"1.6"}
			m.Dependencies = []Dependency{{PackageID: "a.missing"}}
			m.IncompatibleWith = []string{"a.alt"}
		}),
		mkMod("a.alt", SourceSteamWorkshop, func(m *Mod) {
			m.HasSupportedVersions = true
			m.SupportedVersions = []string{"1.7"}
			m.IncompatibleWith = []string{"a.dep"}
		}),
		mkMod("a.noversion", SourceLocal, nil),
		mkMod("a.old", SourceLocal, func(m *Mod) {
			m.HasSupportedVersions = true
			m.SupportedVersions = []string{"1.5"}
		}),
		mkMod("a.legacy", SourceLocal, func(m *Mod) {
			m.LegacyID = true
			m.HasSupportedVersions = true
			m.SupportedVersions = []string{"1.7"}
		}),
		mkMod("dup.mod", SourceLocal, nil),
		mkMod("dup.mod", SourceSteamWorkshop, nil),
		mkMod("", SourceLocal, func(m *Mod) {
			m.Unparseable = true
			m.Name = "Broken"
			m.UnparseableCause = "bad xml"
			m.AboutPath = "/x/About.xml"
		}),
	}
	active := []string{"a.base", "a.dep", "a.alt", "a.noversion", "a.old", "a.legacy", "missing.id"}
	diags := DiagnoseStatic(active, mods)

	if d := findDiag(diags, "duplicate_package_id", "dup.mod"); d == nil {
		t.Error("missing duplicate_package_id")
	} else if d.Severity != SeverityWarning {
		t.Errorf("duplicate severity = %s", d.Severity)
	}
	if d := findDiag(diags, "unparseable_mod"); d == nil || d.Detail != "bad xml" {
		t.Errorf("unparseable_mod = %+v", d)
	}
	if d := findDiag(diags, "missing_mod", "missing.id"); d == nil {
		t.Error("missing missing_mod")
	}
	if d := findDiag(diags, "missing_dependency", "a.dep"); d == nil || d.Severity != SeverityError {
		t.Errorf("missing_dependency = %+v", d)
	}
	if d := findDiag(diags, "incompatible", "a.dep", "a.alt"); d == nil {
		t.Error("missing incompatible")
	}
	if d := findDiag(diags, "unsupported_version", "a.dep"); d == nil || d.Severity != SeverityWarning {
		t.Errorf("only 1.6 should be soft warning: %+v", d)
	}
	if d := findDiag(diags, "unsupported_version", "a.old"); d == nil || d.Severity != SeverityError {
		t.Errorf("1.5 only should be error: %+v", d)
	}
	if d := findDiag(diags, "unknown_version", "a.noversion"); d == nil || d.Severity != SeverityInfo {
		t.Errorf("unknown_version = %+v", d)
	}
	if d := findDiag(diags, "legacy_package_id", "a.legacy"); d == nil || d.Severity != SeverityInfo {
		t.Errorf("legacy_package_id = %+v", d)
	}
	SortDiagnostics(diags)
	// 错误在前，提示在后
	rank := map[Severity]int{SeverityError: 0, SeverityWarning: 1, SeverityInfo: 2}
	for i := 1; i < len(diags); i++ {
		if rank[diags[i-1].Severity] > rank[diags[i].Severity] {
			t.Errorf("severity order broken at %d: %+v before %+v", i, diags[i-1], diags[i])
		}
	}
	// 同级按 Code 稳定排序
	for i := 1; i < len(diags); i++ {
		if diags[i-1].Severity == diags[i].Severity && diags[i-1].Code > diags[i].Code {
			t.Errorf("code order broken at %d: %s before %s", i, diags[i-1].Code, diags[i].Code)
		}
	}

}

func TestDiagnoseDependencyAlternatives(t *testing.T) {
	mods := []*Mod{
		mkMod("a.alt", SourceLocal, nil),
		mkMod("a.dep", SourceLocal, func(m *Mod) {
			m.Dependencies = []Dependency{{PackageID: "a.missing", AlternativeIDs: []string{"a.alt"}}}
		}),
	}
	diags := DiagnoseStatic([]string{"a.dep", "a.alt"}, mods)
	if d := findDiag(diags, "missing_dependency", "a.dep"); d != nil {
		t.Errorf("alternative dependency should satisfy: %+v", d)
	}
	// 未启用替代项时报告
	diags = DiagnoseStatic([]string{"a.dep"}, mods)
	if d := findDiag(diags, "missing_dependency", "a.dep"); d == nil {
		t.Error("expected missing_dependency when alternative not active")
	}
}

func TestResolveActiveSteamSuffixAndDuplicates(t *testing.T) {
	ludeon := mkMod("dup.mod", SourceLudeon, nil)
	local := mkMod("dup.mod", SourceLocal, nil)
	ws := mkMod("dup.mod", SourceSteamWorkshop, func(m *Mod) { m.WorkshopID = "1" })
	mods := []*Mod{ludeon, local, ws}

	resolved, missing := ResolveActive(mods, []string{"dup.mod"})
	if len(missing) != 0 || resolved["dup.mod"] != ludeon {
		t.Errorf("bare id should pick LUDEON: %+v", resolved["dup.mod"])
	}
	resolved, _ = ResolveActive(mods, []string{"Dup.Mod_steam"})
	if resolved["dup.mod"] != ws {
		t.Errorf("_steam suffix should pick workshop: %+v", resolved["dup.mod"])
	}
	// 同来源多个副本按路径稳定排序
	l2 := mkMod("dup.mod", SourceLocal, nil)
	l2.Path = "/a/dup"
	l1 := mkMod("dup.mod", SourceLocal, nil)
	l1.Path = "/z/dup"
	got := SelectModCopy([]*Mod{l1, l2}, false)
	if got != l2 {
		t.Errorf("tie should pick stable smallest path: %+v", got.Path)
	}
	if !HasSteamSuffix("A.B_Steam") || HasSteamSuffix("a.b") {
		t.Error("HasSteamSuffix wrong")
	}
	if NormalizeID("A.B_STEAM") != "a.b" {
		t.Error("NormalizeID should strip steam suffix")
	}
}
