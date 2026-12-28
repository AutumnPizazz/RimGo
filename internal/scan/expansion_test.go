package scan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadExpansionDefs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ExpansionDefs.xml")
	data := `<?xml version="1.0" encoding="utf-8"?>
<Defs>
  <ExpansionDef>
    <defName>Core</defName>
    <label>Core</label>
    <description>Core RimWorld content.</description>
    <linkedMod>Ludeon.RimWorld</linkedMod>
  </ExpansionDef>
  <ExpansionDef>
    <defName>Royalty</defName>
    <label>Royalty</label>
    <description>Royalty description</description>
    <linkedMod>Ludeon.RimWorld.Royalty</linkedMod>
  </ExpansionDef>
  <ExpansionDef>
    <defName>Broken</defName>
    <label>No link</label>
  </ExpansionDef>
</Defs>`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	defs := readExpansionDefs(path)
	if len(defs) != 2 {
		t.Fatalf("defs = %+v", defs)
	}
	if d := defs["ludeon.rimworld.royalty"]; d.Label != "Royalty" || d.Description != "Royalty description" || d.PackageID != "Ludeon.RimWorld.Royalty" {
		t.Errorf("royalty def = %+v", d)
	}
	if defs := readExpansionDefs(filepath.Join(dir, "missing.xml")); defs != nil {
		t.Error("missing file should return nil")
	}
}
