package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeAboutMod(t *testing.T, root string, disabled bool) string {
	t.Helper()
	modDir := filepath.Join(root, "Mod")
	aboutDir := filepath.Join(modDir, "About")
	if err := os.MkdirAll(aboutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "About.xml"
	if disabled {
		name = "About.xml.disabled"
	}
	if err := os.WriteFile(filepath.Join(aboutDir, name), []byte("<ModMetaData/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return modDir
}

func stoppedProcess() *ProcessDetector {
	return &ProcessDetector{ListProcesses: ListProcessNames("bash")}
}

func TestSetModsDisabledRenameRoundTrip(t *testing.T) {
	dir := t.TempDir()
	modDir := makeAboutMod(t, dir, false)
	active := filepath.Join(modDir, "About", "About.xml")
	disabled := active + ".disabled"

	out, err := SetModsDisabled(ModDisableRequest{Disabled: true, Targets: []ModDisableTarget{{Path: modDir, PackageID: "test.mod"}}, Process: stoppedProcess()})
	if err != nil {
		t.Fatal(err)
	}
	if out.Success != 1 || out.Failed != 0 || len(out.Results) != 1 || !out.Results[0].OK || !out.Results[0].Changed {
		t.Fatalf("disable outcome = %+v", out)
	}
	if _, err := os.Stat(active); !os.IsNotExist(err) {
		t.Fatalf("About.xml still exists: %v", err)
	}
	if data, err := os.ReadFile(disabled); err != nil || string(data) != "<ModMetaData/>" {
		t.Fatalf("disabled content = %q, %v", data, err)
	}

	// 已是禁用状态时不重复改名，按成功返回。
	out, err = SetModsDisabled(ModDisableRequest{Disabled: true, Targets: []ModDisableTarget{{Path: modDir}}, Process: stoppedProcess()})
	if err != nil || out.Success != 1 || out.Results[0].Changed {
		t.Fatalf("idempotent disable = %+v, %v", out, err)
	}

	out, err = SetModsDisabled(ModDisableRequest{Disabled: false, Targets: []ModDisableTarget{{Path: modDir}}, Process: stoppedProcess()})
	if err != nil {
		t.Fatal(err)
	}
	if out.Success != 1 || !out.Results[0].Changed {
		t.Fatalf("enable outcome = %+v", out)
	}
	if data, err := os.ReadFile(active); err != nil || string(data) != "<ModMetaData/>" {
		t.Fatalf("enabled content = %q, %v", data, err)
	}
	if _, err := os.Stat(disabled); !os.IsNotExist(err) {
		t.Fatalf("About.xml.disabled still exists: %v", err)
	}

	out, err = SetModsDisabled(ModDisableRequest{Disabled: false, Targets: []ModDisableTarget{{Path: modDir}}, Process: stoppedProcess()})
	if err != nil || out.Success != 1 || out.Results[0].Changed {
		t.Fatalf("idempotent enable = %+v, %v", out, err)
	}
}

func TestSetModsDisabledConflictAndMissing(t *testing.T) {
	dir := t.TempDir()
	modDir := makeAboutMod(t, dir, false)
	aboutDir := filepath.Join(modDir, "About")
	active := filepath.Join(aboutDir, "About.xml")
	disabled := active + ".disabled"
	if err := os.WriteFile(disabled, []byte("old-disabled"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := SetModsDisabled(ModDisableRequest{Disabled: true, Targets: []ModDisableTarget{{Path: modDir}}, Process: stoppedProcess()})
	if err != nil {
		t.Fatal(err)
	}
	if out.Success != 0 || out.Failed != 1 || out.Results[0].OK || !strings.Contains(out.Results[0].Error, "同时存在") {
		t.Fatalf("conflict outcome = %+v", out)
	}
	// 冲突时不覆盖、不删除任一文件。
	for _, p := range []string{active, disabled} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("conflict changed files: %v", err)
		}
	}

	emptyDir := filepath.Join(dir, "Empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err = SetModsDisabled(ModDisableRequest{Disabled: true, Targets: []ModDisableTarget{{Path: emptyDir}}, Process: stoppedProcess()})
	if err != nil {
		t.Fatal(err)
	}
	if out.Success != 0 || out.Failed != 1 || !strings.Contains(out.Results[0].Error, "找不到 About.xml") {
		t.Fatalf("missing outcome = %+v", out)
	}
}

func TestSetModsDisabledBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	good := makeAboutMod(t, filepath.Join(dir, "good"), false)
	conflict := makeAboutMod(t, filepath.Join(dir, "conflict"), false)
	if err := os.WriteFile(filepath.Join(conflict, "About", "About.xml.disabled"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := SetModsDisabled(ModDisableRequest{
		Disabled: true,
		Targets:  []ModDisableTarget{{Path: good, PackageID: "good"}, {Path: conflict, PackageID: "bad"}},
		Process:  stoppedProcess(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Success != 1 || out.Failed != 1 || len(out.Results) != 2 {
		t.Fatalf("batch outcome = %+v", out)
	}
	if !out.Results[0].OK || out.Results[1].OK {
		t.Fatalf("batch results = %+v", out.Results)
	}
	if _, err := os.Stat(filepath.Join(good, "About", "About.xml.disabled")); err != nil {
		t.Fatalf("good mod not disabled: %v", err)
	}
}

func TestSetModsDisabledProcessChecks(t *testing.T) {
	dir := t.TempDir()
	modDir := makeAboutMod(t, dir, false)
	active := filepath.Join(modDir, "About", "About.xml")

	running := &ProcessDetector{ListProcesses: ListProcessNames("RimWorld")}
	_, err := SetModsDisabled(ModDisableRequest{Disabled: true, Targets: []ModDisableTarget{{Path: modDir}}, Process: running})
	if !errors.Is(err, ErrGameRunning) {
		t.Fatalf("running err = %v", err)
	}
	if _, err := os.Stat(active); err != nil {
		t.Fatalf("running should not modify files: %v", err)
	}

	uncertain := &ProcessDetector{ListProcesses: func() ([]ProcessInfo, error) { return nil, errors.New("无法枚举进程") }}
	_, err = SetModsDisabled(ModDisableRequest{Disabled: true, Targets: []ModDisableTarget{{Path: modDir}}, Process: uncertain})
	if !errors.Is(err, ErrNeedConfirm) {
		t.Fatalf("uncertain err = %v", err)
	}
	var ce *ConfirmError
	if !errors.As(err, &ce) || ce.Reason != ConfirmProcessUncertain {
		t.Fatalf("uncertain reason = %#v", err)
	}
	if _, err := os.Stat(active); err != nil {
		t.Fatalf("uncertain cancel should not modify files: %v", err)
	}

	out, err := SetModsDisabled(ModDisableRequest{Disabled: true, Targets: []ModDisableTarget{{Path: modDir}}, Process: uncertain, ConfirmProcessUncertain: true})
	if err != nil || out.Success != 1 || !out.ProcessUncertain {
		t.Fatalf("confirmed uncertain = %+v, %v", out, err)
	}
}
