package agent

import (
	"os"

	"github.com/root462/NovaDesk/internal/edit"
	"github.com/root462/NovaDesk/internal/lazyre"
)

// piNovaDeskExt matches a Pi package source for the pi-novadesk extension:
// npm:pi-novadesk, npm:pi-novadesk@0.1.6, or a path or git source ending in it.
var piNovaDeskExt = lazyre.New(`(^|[:/\\])pi-novadesk(@[^/\\]*)?(#.*)?$`)

// piNovaDeskInstalled says Pi's settings.json lists the pi-novadesk extension
// in "packages". It serves provider "novadesk" from novadesk's live catalog,
// and warns at every start while models.json also names providers.novadesk:
// that block gives every model one baseUrl and a frozen list. A settings
// file that can't be read is unknown, so not installed.
func piNovaDeskInstalled(settings string) bool {
	return piPackageListed(settings, piNovaDeskExt.MatchString)
}

// dropPiBlock takes novadesk's own providers.novadesk out of models.json, the
// rest of the file as it was, after keeping a copy of the file beside it
// (models.json.before-pi-novadesk, the first one kept). off is wiringOff for
// the block: "" says it points at this gateway with novadesk's key, so it is
// novadesk's; any other block is the user's and stays.
func dropPiBlock(modelsPath string, off func() string) error {
	if !edit.HasJSON(modelsPath, "providers."+novadeskID) || off() != "" {
		return nil
	}
	if raw, err := os.ReadFile(modelsPath); err == nil {
		if _, e := os.Stat(modelsPath + ".before-pi-novadesk"); e != nil {
			if err := edit.WriteAtomic(modelsPath+".before-pi-novadesk", raw); err != nil {
				return err
			}
		}
	}
	return edit.DelJSON(modelsPath, "providers."+novadeskID)
}
