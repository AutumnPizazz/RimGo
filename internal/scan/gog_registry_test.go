package scan

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProbeWindowsGOGRegistrySubtree(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "Users", "u")
	game1 := filepath.Join(root, "GOG", "RimWorld")
	game2 := filepath.Join(root, "GOG2", "RimWorld second")
	makeGameDir(t, game1)
	makeGameDir(t, game2)
	var queried []string
	env := &Env{
		Platform: PlatformWindows,
		Home:     home,
		Getenv:   func(string) string { return "" },
		ReadRegistrySubtree: func(hive, key, value string) []string {
			queried = append(queried, hive+"|"+key+"|"+value)
			if hive == "HKLM" && strings.Contains(key, `GOG.com\Games`) && value == "path" {
				return []string{game1, game2}
			}
			return nil
		},
	}
	res := Probe(env)
	found := map[string]bool{}
	for _, g := range res.GameDirs {
		found[filepath.Clean(g.Path)] = true
	}
	for _, want := range []string{game1, game2} {
		if !found[filepath.Clean(want)] {
			t.Errorf("missing GOG game %s; got %+v", want, res.GameDirs)
		}
	}
	if len(queried) == 0 {
		t.Error("subtree callback not called")
	}
}
