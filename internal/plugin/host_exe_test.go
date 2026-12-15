package plugin

import (
	"os"
	"slices"
	"testing"
)

// A plugin is told this novadesk's executable, for `tui-helper`, and one
// set in novadesk's own environment is not passed on in its place.
func TestHostToldNovaDeskExe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := hostEnv([]string{"PATH=/usr/bin", "NOVADESK_EXE=/somewhere/else"})
	if !slices.Contains(env, "NOVADESK_EXE="+exe) {
		t.Errorf("no NOVADESK_EXE=%s in %q", exe, env)
	}
	if slices.Contains(env, "NOVADESK_EXE=/somewhere/else") {
		t.Errorf("the environment's own NOVADESK_EXE passed on: %q", env)
	}
}
