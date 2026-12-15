package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The novadesk-api skill (internal/gateway/testdata/novadesk-api, the
// gateway's TestNovaDeskAPISkillMatchesTheHandlers) tells an agent that
// novadesk wasn't wired into to find the gateway by `novadesk status --json`'s
// url: the field is the one that command writes.
func TestStatusJSONHasTheURLTheAPISkillReads(t *testing.T) {
	b, err := os.ReadFile("../gateway/testdata/novadesk-api/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "`novadesk status --json` prints its `url`") || !strings.Contains(statusUsage, "--json") {
		t.Fatal("the skill names another way to find the gateway")
	}
	out, err := json.Marshal(status{URL: "http://127.0.0.1:3425"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if json.Unmarshal(out, &m); m["url"] != "http://127.0.0.1:3425" {
		t.Fatalf("novadesk status --json writes %s", out)
	}
}
