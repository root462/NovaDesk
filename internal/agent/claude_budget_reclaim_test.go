package agent

import (
	"testing"

	"github.com/root462/NovaDesk/internal/edit"
	"github.com/root462/NovaDesk/internal/gateway"
	"github.com/root462/NovaDesk/internal/provider"
	"github.com/root462/NovaDesk/internal/settings"
)

// #4574 (ggbdpq): two novadesks wrote stash.json at once, and the one that
// read it first wrote it back without the other's claude.model_budgets.
// The modelSettings rows novadesk had written for Claude Desktop's ids then
// had no record, read as the user's own, and were never written again: a
// 1M model under Full window stayed at 272000. stash.json is now held
// across processes (TestStashKeepsWhatAnotherNovaDeskWroteMeanwhile); a row
// already left so, under an id only novadesk makes and at a window novadesk
// writes, is novadesk's again. A row of another value there is the user's.
func TestClaudeUnrecordedBudgetsReclaimed(t *testing.T) {
	home, path := desktopWindowSandbox(t)
	ids := map[string]string{}
	for _, e := range provider.Catalog() {
		ids[e.ID] = gateway.DesktopID(e)
	}
	glm := ids["v/glm"]
	if !gateway.NovaDeskAlias(glm) {
		t.Fatalf("v/glm is listed to Desktop as %q, not an id of novadesk's", glm)
	}
	const theirs = "mythos-novadesk-2113000650"
	if !gateway.NovaDeskAlias(theirs) {
		t.Fatalf("%s is not an id of novadesk's", theirs)
	}
	if err := settings.Save(settings.Settings{FullContext: true}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, `{"theme":"dark","modelSettings":{"`+glm+`":{"autoCompactWindow":272000},"`+theirs+`":{"autoCompactWindow":150000},"mine":{"autoCompactWindow":272000}}}`)
	forget("claude.model_budgets")
	if err := claudeDesktop(home).Field("provider").Set("novadesk"); err != nil {
		t.Fatal(err)
	}
	if err := claude(home).Sync(); err != nil {
		t.Fatal(err)
	}
	if v, _ := edit.GetJSON(path, budgetPath(glm)); v == "272000" {
		t.Fatalf("the 1M GLM is still held to 272000 under Full window: %s", readFile(path))
	}
	for k, want := range map[string]string{theirs: "150000", "mine": "272000"} {
		if v, _ := edit.GetJSON(path, budgetPath(k)); v != want {
			t.Errorf("the user's %s: %q; want %q: %s", k, v, want, readFile(path))
		}
	}
}
