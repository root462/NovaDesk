package plugin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// versionsOnly is what npm says of each package when it names only a
// version.
func versionsOnly(v map[string]string) map[string]NPM {
	out := map[string]NPM{}
	for k, x := range v {
		out[k] = NPM{Version: x}
	}
	return out
}

func asNovaDesk(t *testing.T, v string) {
	t.Helper()
	was := NovaDeskVersion
	NovaDeskVersion = v
	t.Cleanup(func() { NovaDeskVersion = was })
}

func TestNeedsOf(t *testing.T) {
	for engine, want := range map[string]string{
		">=0.1.5217":    "0.1.5217",
		">= 0.1.5217":   "0.1.5217",
		">=v0.1.4246":   "0.1.4246",
		"":              "",
		"*":             "",
		"0.1.5217":      "",
		"^0.1.5217":     "",
		">=0.1.5217 <1": "",
		">=next":        "",
	} {
		if got := needsOf(engine); got != want {
			t.Errorf("needsOf(%q) = %q, want %q", engine, got, want)
		}
	}
}

// A plugin written against the old 0.1.<build> numbering (>=0.1.3427) runs
// on 0.1.1, whose semver numbering began after the import; a requirement of
// that numbering is still held back from an older release.
func TestLegacyRequirementRunsOnRenumberedNovaDesk(t *testing.T) {
	for _, c := range []struct{ needs, have, want string }{
		{"0.1.3427", "0.1.1", ""},
		{"0.1.676", "0.1.1", ""},
		{"0.1.6322", "0.1.0", ""},
		{"0.1.3427", "0.1.3400", "0.1.3427"},
		{"0.1.5217", "0.1.5100", "0.1.5217"},
		{"0.1.2", "0.1.1", "0.1.2"},
	} {
		asNovaDesk(t, c.have)
		if got := newerThanThis(c.needs); got != c.want {
			t.Errorf("newerThanThis(%q) on %s = %q, want %q", c.needs, c.have, got, c.want)
		}
	}
}

// npm's answer names the novadesk a version needs (engines.novadesk), and an
// engines this doesn't read loses nothing else.
func TestNPMToldTheNovaDeskItNeeds(t *testing.T) {
	fakeNPM(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/downloads/"):
			w.Write([]byte(`{"downloads":1}`))
		case strings.Contains(r.URL.Path, "listed"):
			w.Write([]byte(`{"version":"2.0.0","engines":["node"]}`))
		default:
			w.Write([]byte(`{"version":"0.1.12","engines":{"node":">=18","novadesk":">=0.1.5217"}}`))
		}
	})
	got := latestOf(context.Background(), []string{"opencode-x-needs", "listed-engines"})
	if x := got["opencode-x-needs"]; x.Version != "0.1.12" || x.Needs != "0.1.5217" {
		t.Errorf("engines.novadesk: %+v", x)
	}
	if x := got["listed-engines"]; x.Version != "2.0.0" || x.Needs != "" {
		t.Errorf("engines as a list: %+v", x)
	}
}

// A plugin's newest version that needs a newer novadesk than this one isn't
// installed by the hourly update, nor waits for the reader: a novadesk that
// doesn't update itself with its plugins (a Docker image, a server's
// `novadesk serve`) keeps the version it runs. earayu on X: agy-tui 0.1.11,
// needing 0.1.5217, reached a server's older novadesk and refused every
// request with tools.
func TestCheckUpdatesHoldsAVersionThisNovaDeskCantRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	const (
		needy  = "@novadesk-community/opencode-agy-tui-auth"
		fine   = "@novadesk-community/opencode-zed-auth"
		theirs = "opencode-gemini-auth"
	)
	if err := save(List{Plugins: []Entry{{Spec: needy + "@latest"}, {Spec: fine + "@latest"}, {Spec: theirs + "@latest"}}}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{needy, fine, theirs} {
		installedAt(t, p, "0.1.10")
	}
	latest := map[string]NPM{
		needy:  {Version: "0.1.12", Needs: "0.1.5217"},
		fine:   {Version: "0.1.12", Needs: "0.1.5000"},
		theirs: {Version: "0.2.0", Needs: "0.1.5217"},
	}
	var installed []string
	was, wasInstall := latestOf, installNewest
	t.Cleanup(func() { latestOf, installNewest = was, wasInstall })
	latestOf = func(context.Context, []string) map[string]NPM { return latest }
	installNewest = func(_ context.Context, pkg, v string) error {
		installed = append(installed, pkg)
		installedAt(t, pkg, v)
		return nil
	}

	asNovaDesk(t, "0.1.5100")
	if _, err := CheckUpdates(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Join(installed, ",") != fine || Installed(needy+"@latest") != "0.1.10" {
		t.Fatalf("on novadesk 0.1.5100 installed %v, %s at %s", installed, needy, Installed(needy+"@latest"))
	}
	if w := PendingUpdates().Waiting; len(w) != 0 {
		t.Fatalf("waiting for a version this novadesk can't run: %+v", w)
	}

	// the novadesk it needs, or a build from source, takes it
	for _, v := range []string{"0.1.5217", "dev"} {
		installedAt(t, needy, "0.1.10")
		installed = nil
		asNovaDesk(t, v)
		if _, err := CheckUpdates(context.Background()); err != nil {
			t.Fatal(err)
		}
		if strings.Join(installed, ",") != needy || Installed(needy+"@latest") != "0.1.12" {
			t.Fatalf("on novadesk %s installed %v", v, installed)
		}
	}
}

// Upgrading, updating every plugin or adding one at its newest version
// leaves alone a version that needs a newer novadesk, and says why; bun is
// never run for it.
func TestInstallRefusesAVersionThisNovaDeskCantRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake bun is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	ran := filepath.Join(dir, "bun-ran")
	bun := filepath.Join(dir, "bun")
	if err := os.WriteFile(bun, []byte("#!/bin/sh\necho \"$@\" >> '"+ran+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOVADESK_BUN", bun)
	// the dist branch bun's failure falls back to: none here
	dist := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(dist.Close)
	wasDist := distBase
	distBase = dist.URL
	t.Cleanup(func() { distBase = wasDist })
	fakeNPM(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/downloads/") {
			w.Write([]byte(`{"downloads":1}`))
			return
		}
		w.Write([]byte(`{"version":"0.1.12","engines":{"novadesk":">=0.1.5217"}}`))
	})
	const pkg = "@novadesk-community/opencode-agy-tui-auth"
	if err := save(List{Plugins: []Entry{{Spec: pkg + "@latest"}}}); err != nil {
		t.Fatal(err)
	}
	installedAt(t, pkg, "0.1.10")
	asNovaDesk(t, "0.1.5100")
	ctx := context.Background()

	var need *NeedsNovaDeskError
	err := Upgrade(ctx, pkg)
	if !errors.As(err, &need) || need.Version != "0.1.12" || need.Needs != "0.1.5217" || need.Have != "0.1.5100" {
		t.Fatalf("Upgrade: %v", err)
	}
	if !strings.Contains(err.Error(), "needs novadesk 0.1.5217 or newer") || !strings.Contains(err.Error(), "update novadesk") {
		t.Fatalf("Upgrade said %q", err)
	}
	if err := Update(ctx); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := add(ctx, pkg, ""); !errors.As(err, &need) {
		t.Fatalf("adding at its newest: %v", err)
	}
	if b, err := os.ReadFile(ran); err == nil {
		t.Fatalf("bun ran: %s", b)
	}
	if Installed(pkg+"@latest") != "0.1.10" {
		t.Fatalf("installed %s", Installed(pkg+"@latest"))
	}

	// the novadesk it needs runs bun for it
	asNovaDesk(t, "0.1.5217")
	if err := Upgrade(ctx, pkg); err == nil || errors.As(err, &need) {
		t.Fatalf("on novadesk 0.1.5217: %v", err)
	}
	if _, err := os.Stat(ran); err != nil {
		t.Fatal("bun wasn't run on the novadesk the version needs")
	}
}
