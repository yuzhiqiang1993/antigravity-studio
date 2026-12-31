package paths

import (
	"path/filepath"
	"testing"
)

func TestControlFileFollowsStudioRoot(t *testing.T) {
	home, config, isolated := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("ANTIGRAVITY_STUDIO_HOME", home)
	check := func(p *AppDataPaths, root, file string) {
		t.Helper()
		if p.RootDir() != root || p.ConfigFile() != file || p.ControlStateFile() != filepath.Join(root, "control.json") {
			t.Fatalf("路径不一致：root=%q config=%q control=%q", p.RootDir(), p.ConfigFile(), p.ControlStateFile())
		}
	}
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", "")
	check(NewAppDataPaths(), home, filepath.Join(home, ConfigFileName))
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", config)
	check(NewAppDataPaths(), config, filepath.Join(config, ConfigFileName))
	customFile := filepath.Join(config, "custom.json")
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", customFile)
	check(NewAppDataPaths(), config, customFile)
	check(NewAppDataPaths(isolated), isolated, filepath.Join(isolated, ConfigFileName))
}
