package plugin

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/root462/NovaDesk/internal/update"
)

// NovaDeskVersion is this novadesk's own version, set at start (cli.Main);
// "dev", a build from source, takes every plugin.
var NovaDeskVersion = "dev"

// needsOf is the lowest novadesk a package.json's engines.novadesk names:
// ">=0.1.5217" (the form the community's plugins write), "" for none or
// any other form, which nothing is held back for.
func needsOf(engine string) string {
	v, ok := strings.CutPrefix(strings.TrimSpace(engine), ">=")
	if !ok {
		return ""
	}
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if strings.ContainsAny(v, " <>|^~*") || !update.Released(v) {
		return ""
	}
	return v
}

// engineNovaDesk is engines.novadesk of a package.json's engines, "" when it
// names none or isn't an object of strings.
func engineNovaDesk(raw json.RawMessage) string {
	var e struct {
		NovaDesk string `json:"novadesk"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return ""
	}
	return e.NovaDesk
}

// tooNew is the novadesk the version of pkg npm told last as its newest
// needs, when that is newer than this one; "" when it runs here or isn't
// known. Nothing is asked: npm's last answer (an update's look, Discover,
// newestOf) is read. A novadesk isn't updated with its plugins everywhere
// (a Docker image, a server's `novadesk serve`), so the hourly update
// brought a plugin that needs a newer novadesk onto one that can't run it
// (earayu on X: agy-tui 0.1.11, needing 0.1.5217, on a server's older
// novadesk, every request with tools refused).
func tooNew(pkg, version string) string {
	if !update.Released(NovaDeskVersion) {
		return ""
	}
	npmMu.Lock()
	e, ok := npmCached()[pkg]
	npmMu.Unlock()
	if !ok || e.Info.Version == "" || (version != "" && e.Info.Version != version) {
		return ""
	}
	return newerThanThis(e.Info.Needs)
}

// newerThanThis is needs when it is a novadesk newer than this one, else "".
// A requirement from the old 0.1.<build> numbering is met by 0.1.0's semver
// numbering (update.LegacyNeeds).
func newerThanThis(needs string) string {
	if needs == "" || !update.Released(NovaDeskVersion) || update.LegacyNeeds(needs, NovaDeskVersion) || !update.Newer(needs, NovaDeskVersion) {
		return ""
	}
	return needs
}

// NeedsNovaDeskError is a plugin version refused for needing a newer
// novadesk than this one.
type NeedsNovaDeskError struct {
	Package, Version, Needs, Have string
}

func (e *NeedsNovaDeskError) Error() string {
	v := e.Version
	if v == "" {
		v = "its newest version"
	}
	return fmt.Sprintf("%s %s needs novadesk %s or newer, and this novadesk is %s: update novadesk first", e.Package, v, e.Needs, e.Have)
}

// refuseTooNew is the error for installing pkg at version ("" for its
// newest) when npm's newest is that version and needs a newer novadesk.
func refuseTooNew(pkg, version string) error {
	if needs := tooNew(pkg, version); needs != "" {
		if version == "" {
			npmMu.Lock()
			version = npmCached()[pkg].Info.Version
			npmMu.Unlock()
		}
		return &NeedsNovaDeskError{Package: pkg, Version: version, Needs: needs, Have: NovaDeskVersion}
	}
	return nil
}

// refuseLatestTooNew is refuseTooNew for an npm spec that installs the
// newest version (name@latest); one naming a version or range is the
// user's choice and goes as it says.
func refuseLatestTooNew(spec string) error {
	if IsPath(spec) || IsGit(spec) {
		return nil
	}
	if v := strings.TrimPrefix(spec, Name(spec)); v != "" && v != "@latest" {
		return nil
	}
	return refuseTooNew(Name(spec), "")
}
