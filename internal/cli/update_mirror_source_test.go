package cli

import (
	"strings"
	"testing"

	"github.com/root462/NovaDesk/internal/settings"
)

// novadesk update mirror says where updates come from as Settings' update
// source has it: on GitHub only it never names novadesk.careke.cn (coldin04 on
// X), on novadesk.careke.cn only it says no mirror is used.
func TestUpdateMirrorSaysTheSource(t *testing.T) {
	groupsHome(t)
	for _, c := range []struct {
		source, mirror string
		want, never    string
	}{
		{"", "", "novadesk.careke.cn, and from GitHub when that fails", "GitHub alone"},
		{settings.UpdateSourceGitHub, "", "from GitHub alone", "novadesk.careke.cn"},
		{settings.UpdateSourceGitHub, "https://mirror.example/", "through https://mirror.example/", "novadesk.careke.cn"},
		{settings.UpdateSourceSite, "https://mirror.example/", "no mirror is used", "mirror.example"},
	} {
		s := settings.Load()
		s.UpdateSource, s.UpdateMirror = c.source, c.mirror
		if err := settings.Save(s); err != nil {
			t.Fatal(err)
		}
		out, err := stdoutOf(t, func() error { return updateCmd([]string{"update", "mirror"}) })
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, c.want) || strings.Contains(out, c.never) {
			t.Errorf("source %q mirror %q: %q", c.source, c.mirror, out)
		}
	}
}
