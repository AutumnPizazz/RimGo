package scan

import (
	"path/filepath"
	"testing"
)

func TestScanLoadFoldersVariants(t *testing.T) {
	root := t.TempDir()
	local := filepath.Join(root, "Mods")
	// 有 1.7 内容
	writeAbout(t, filepath.Join(local, "Has17"), `<ModMetaData><packageId>a.has17</packageId><name>Has</name></ModMetaData>`)
	writeFile(t, filepath.Join(local, "Has17", "LoadFolders.xml"), `<loadFolders><v1.7><li>/</li><li>1.7</li></v1.7></loadFolders>`)
	// 只有旧版本块
	writeAbout(t, filepath.Join(local, "OldOnly"), `<ModMetaData><packageId>a.oldonly</packageId><name>Old</name></ModMetaData>`)
	writeFile(t, filepath.Join(local, "OldOnly", "LoadFolders.xml"), `<loadFolders><v1.6><li>/</li></v1.6></loadFolders>`)
	// 空 1.7 块
	writeAbout(t, filepath.Join(local, "Empty17"), `<ModMetaData><packageId>a.empty17</packageId><name>Empty</name></ModMetaData>`)
	writeFile(t, filepath.Join(local, "Empty17", "LoadFolders.xml"), `<loadFolders><v1.7></v1.7></loadFolders>`)
	// LoadFolders.xml 损坏，扫描不应失败，只当作无该文件
	writeAbout(t, filepath.Join(local, "BrokenLF"), `<ModMetaData><packageId>a.brokenlf</packageId><name>BrokenLF</name></ModMetaData>`)
	writeFile(t, filepath.Join(local, "BrokenLF", "LoadFolders.xml"), `<loadFolders><v1.7>`)
	// 无 LoadFolders.xml
	writeAbout(t, filepath.Join(local, "NoLF"), `<ModMetaData><packageId>a.nolf</packageId><name>NoLF</name></ModMetaData>`)

	res := Scan(ScanInput{LocalModDirs: []string{local}})
	byID := map[string]*Mod{}
	for _, m := range res.Mods {
		byID[m.PackageID] = m
	}
	if m := byID["a.has17"]; m == nil || !m.HasLoadFolders || !m.Has17Block || !m.Has17Content {
		t.Errorf("has17 = %+v", m)
	}
	if m := byID["a.oldonly"]; m == nil || !m.HasLoadFolders || m.Has17Block || m.Has17Content {
		t.Errorf("oldonly = %+v", m)
	}
	if m := byID["a.empty17"]; m == nil || !m.HasLoadFolders || !m.Has17Block || m.Has17Content {
		t.Errorf("empty17 = %+v", m)
	}
	if m := byID["a.brokenlf"]; m == nil || m.Unparseable || m.HasLoadFolders {
		t.Errorf("brokenlf = %+v", m)
	}
	if m := byID["a.nolf"]; m == nil || m.HasLoadFolders || m.Has17Content {
		t.Errorf("nolf = %+v", m)
	}
}
