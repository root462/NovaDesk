package edit

import (
	"os"
	"strings"
	"testing"
)

// moshiKimi is what moshi-hook 0.4.69 appends to Kimi Code's config.toml,
// byte for byte: `moshi-hook install --target kimi` in a sandbox HOME, only
// its own path made /Users/x/.local/bin. A blank line, then fourteen
// [[hooks]], each under "# moshi-hook: managed Kimi hook - do not edit" and
// each followed by a blank line, the last too, so the file ends "\n\n".
// `moshi-hook doctor` says "kimi: hooks out of date" unless the file ends
// in exactly these bytes (tried by hand: the last newline taken off, the
// first blank line taken off, a table after it or between two of its
// [[hooks]] each fail it; a table before it passes).
var moshiKimi = func() string {
	b, err := os.ReadFile("testdata/moshi-hook-0.4.69-kimi.toml")
	if err != nil {
		panic(err)
	}
	return string(b)
}()

// moshiBlock is moshiKimi from its first comment: after a file's own text
// and a blank line, as moshi-hook leaves it.
var moshiBlock = strings.TrimPrefix(moshiKimi, "\n")

// appended is s as a novadesk before 0.1.5239 appended a table after it: its
// blank lines trimmed, one in their place.
func appended(s string) string { return strings.TrimRight(s, "\n") + "\n\n" }

// pluginCCBlock is kimi-plugin-cc's block as #5614 shows it: BEGIN and END
// markers around one [[hooks]].
const pluginCCBlock = `# === BEGIN kimi-plugin-cc-managed:codex (v2.5.4) ===
# DO NOT EDIT — managed by /kimi:setup.
[[hooks]]
event = "PreToolUse"
command = "'/opt/homebrew/bin/node' '/Users/x/.claude/plugins/kimi/approval-hook.js'"
timeout = 15
# === END kimi-plugin-cc-managed:codex ===
`

// A table written again in place, or taken out, keeps the comments after
// its last key: they lead into the next header, moshi-hook's block in
// Kimi Code's config.toml, which [secondary_model.models] comes right
// before once novadesk put it there (#5614's class, on the one-table writers).
func TestTOMLTableWritersKeepTheNextBlocksComment(t *testing.T) {
	for _, block := range []string{moshiBlock, pluginCCBlock} {
		const top = "default_model = \"novadesk/think/deep\"\n\n[secondary_model]\ndefault_model = \"novadesk/think/deep\"\n\n"
		const pool = "[secondary_model.models]\n\"novadesk/think/deep\" = \"\"\n\n"
		p := tmpFile(t, "config.toml", top+pool+block)

		if err := SetTOMLTable(p, "secondary_model.models", KV{Path: `"novadesk/think/deep"`, Value: ""}, KV{Path: `"novadesk/think/wide"`, Value: ""}); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, top+"[secondary_model.models]\n\"novadesk/think/deep\" = \"\"\n\"novadesk/think/wide\" = \"\"\n\n"+block)

		if err := DelTOMLTable(p, "secondary_model.models"); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, top+block)

		// its last key out takes the table with it
		if err := DelTOMLKey(p, "secondary_model", "default_model"); err != nil {
			t.Fatal(err)
		}
		got := read(t, p)
		if !strings.HasSuffix(got, "\n\n"+block) || strings.Contains(got, "secondary_model") {
			t.Fatalf("got:\n%s", got)
		}
	}
}

// novadesk's tables already in the file are written again where they are, a
// new one goes beside them, and one gone leaves the comments after it: a
// block another tool keeps at the end of the file (moshi-hook, which wants
// its own the file's tail, @CNSA0422 on X) stays the tail, byte for byte,
// through every sync.
func TestSetTOMLTablesInPlaceBeforeAManagedTail(t *testing.T) {
	const head = `default_model = "novadesk/deepseek/deepseek-chat"

[providers.novadesk]
type = "kimi"
base_url = "http://127.0.0.1:3425/v1"
api_key = "novadesk"

`
	const chat = `[models."novadesk/deepseek/deepseek-chat"]
provider = "novadesk"
model = "deepseek/deepseek-chat"
max_context_size = 131072

`
	const reasoner = `[models."novadesk/deepseek/deepseek-reasoner"]
provider = "novadesk"
model = "deepseek/deepseek-reasoner"
max_context_size = 131072

`
	const user = `[loop_control]
max_steps_per_turn = 100

`
	model := func(name string, size int) Table {
		return Table{Name: `models."novadesk/` + name + `"`, KVs: []KV{
			{Path: "provider", Value: "novadesk"},
			{Path: "model", Value: name},
			{Path: "max_context_size", Value: size},
		}}
	}
	for _, block := range []string{moshiBlock, pluginCCBlock} {
		p := tmpFile(t, "config.toml", head+chat+reasoner+user+block)
		sync := []Table{model("deepseek/deepseek-chat", 262144), model("glm/glm-5", 200000)}
		want := head + `[models."novadesk/deepseek/deepseek-chat"]
provider = "novadesk"
model = "deepseek/deepseek-chat"
max_context_size = 262144

[models."novadesk/glm/glm-5"]
provider = "novadesk"
model = "glm/glm-5"
max_context_size = 200000

` + user + block
		for range 2 { // the next sync finds it as it left it
			if err := SetTOMLTables(p, []string{`models."novadesk/`}, sync); err != nil {
				t.Fatal(err)
			}
			assertTOMLContent(t, p, want)
		}
		if err := SetTOMLTables(p, []string{`models."novadesk/`}, nil); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, head+user+block)
	}
}

// With none of novadesk's tables in the file yet, a new one goes before a
// block a comment leads into at the end, not after it: novadesk's model
// tables, and [secondary_model] with its pool, which the subagent fields
// add a key and a table at a time.
func TestNewTOMLTablesGoBeforeAManagedTail(t *testing.T) {
	const own = `default_model = "kimi-code/kimi-for-coding"

[providers."managed:kimi-code"]
type = "kimi"
base_url = "https://api.kimi.com/coding/v1"
api_key = ""

`
	for _, block := range []string{moshiBlock, pluginCCBlock, pluginCCBlock + "\n" + moshiBlock} {
		p := tmpFile(t, "config.toml", own+block)
		if err := SetTOMLTable(p, "providers.novadesk", KV{Path: "type", Value: "kimi"}); err != nil {
			t.Fatal(err)
		}
		if err := SetTOMLTables(p, []string{`models."novadesk/`}, []Table{{Name: `models."novadesk/a"`, KVs: []KV{{Path: "provider", Value: "novadesk"}}}}); err != nil {
			t.Fatal(err)
		}
		if err := SetTOMLKey(p, "secondary_model", "default_model", "novadesk/a"); err != nil {
			t.Fatal(err)
		}
		if err := SetTOMLTable(p, "secondary_model.models", KV{Path: `"novadesk/a"`, Value: ""}); err != nil {
			t.Fatal(err)
		}
		// the tail block is the last run of tables under one comment:
		// moshi-hook's fourteen [[hooks]] whole, not its last one only
		// (@CNSA0422 on X, 0.1.5239); what is above it (another tool's
		// block too) is left where it is
		tail := block
		if strings.HasSuffix(block, moshiBlock) {
			tail = moshiBlock
		}
		assertTOMLContent(t, p, strings.TrimSuffix(own+block, tail)+`[providers.novadesk]
type = "kimi"

[models."novadesk/a"]
provider = "novadesk"

[secondary_model]
default_model = "novadesk/a"

[secondary_model.models]
"novadesk/a" = ""

`+tail)
	}
}

// A file with no comment leading into a header at its end gets a new table
// at the end, as before.
func TestNewTOMLTableAtTheEndWithNoManagedTail(t *testing.T) {
	const doc = "# my settings\ntop = 1\n\n[a]\nx = 1\n# about b\n\n[b]\ny = 2\n"
	p := tmpFile(t, "config.toml", doc)
	if err := SetTOMLTables(p, []string{"own."}, []Table{{Name: "own.c", KVs: []KV{{Path: "z", Value: 3}}}}); err != nil {
		t.Fatal(err)
	}
	assertTOMLContent(t, p, doc+"\n[own.c]\nz = 3\n")
}

// A file every sync before this left with novadesk's tables after another
// tool's block (@CNSA0422's, after novadesk appended them past moshi-hook's)
// gets them moved before it once; a comment the user wrote over one of
// novadesk's tables is not such a block.
func TestSetTOMLTablesMovesItsOwnFromAfterAManagedTail(t *testing.T) {
	const head = "default_model = \"novadesk/a\"\n\n[loop_control]\nmax_steps_per_turn = 100\n\n"
	const a = "[models.\"novadesk/a\"]\nprovider = \"novadesk\"\n"
	const b = "[models.\"novadesk/b\"]\nprovider = \"novadesk\"\n"
	given := []Table{
		{Name: `models."novadesk/a"`, KVs: []KV{{Path: "provider", Value: "novadesk"}}},
		{Name: `models."novadesk/b"`, KVs: []KV{{Path: "provider", Value: "novadesk"}}},
	}
	for _, block := range []string{moshiBlock, pluginCCBlock} {
		p := tmpFile(t, "config.toml", appended(head+block)+a+"\n"+b)
		for range 2 {
			if err := SetTOMLTables(p, []string{`models."novadesk/`}, given); err != nil {
				t.Fatal(err)
			}
			assertTOMLContent(t, p, head+a+"\n"+b+"\n"+block)
		}
	}
	const mine = "# the one I use most\n" + a
	p := tmpFile(t, "config.toml", head+mine+"\n"+b)
	if err := SetTOMLTables(p, []string{`models."novadesk/`}, given); err != nil {
		t.Fatal(err)
	}
	assertTOMLContent(t, p, head+mine+"\n"+b)
}

// A write keeps the blank lines a file ends in: moshi-hook's block ends in
// one, and every writer novadesk uses on Kimi Code's config.toml (a table, a
// key, a top-level key, novadesk's model tables, in and out) leaves the file
// ending in moshi-hook's bytes, so its doctor finds them (@CNSA0422 on X:
// 0.1.5239 trimmed "\n\n" to "\n"). Taking it all out again gives the file
// back byte for byte; so does a file of the user's own ending in blank
// lines.
func TestTOMLWritersKeepTheFilesEnding(t *testing.T) {
	const own = "default_model = \"kimi-code/kimi-for-coding\"\n\n[loop_control]\nmax_steps_per_turn = 100\n"
	models := []Table{{Name: `models."novadesk/a"`, KVs: []KV{{Path: "provider", Value: "novadesk"}}}}
	for _, doc := range []string{own + moshiKimi, moshiKimi, own + "\n\n", own + "\n \n\n"} {
		p := tmpFile(t, "config.toml", doc)
		end := doc[len(strings.TrimRight(doc, " \n")):]
		check := func(step string) {
			t.Helper()
			got := read(t, p)
			if !strings.HasSuffix(got, end) || strings.HasSuffix(got, "\n"+end) {
				t.Fatalf("%s: the end %q is not the file's %q:\n%s", step, got[len(strings.TrimRight(got, " \n")):], end, got)
			}
			if strings.Contains(doc, moshiKimi) && (!strings.HasSuffix(got, moshiKimi) || strings.Count(got, "# moshi-hook:") != 14) {
				t.Fatalf("%s: moshi-hook's block isn't the file's tail:\n%s", step, got)
			}
		}
		steps := []struct {
			name string
			do   func() error
		}{
			{"top-level key", func() error { return SetTOMLTop(p, KV{Path: "default_thinking", Value: true}) }},
			{"provider table", func() error { return SetTOMLTable(p, "providers.novadesk", KV{Path: "type", Value: "kimi"}) }},
			{"model tables", func() error { return SetTOMLTables(p, []string{`models."novadesk/`}, models) }},
			{"secondary key", func() error { return SetTOMLKey(p, "secondary_model", "default_model", "novadesk/a") }},
			{"model tables again", func() error { return SetTOMLTables(p, []string{`models."novadesk/`}, models) }},
			{"secondary out", func() error { return DelTOMLTable(p, "secondary_model") }},
			{"model tables out", func() error { return SetTOMLTables(p, []string{`models."novadesk/`}, nil) }},
			{"provider out", func() error { return DelTOMLTable(p, "providers.novadesk") }},
			{"top-level key out", func() error { return DelTOMLTop(p, "default_thinking") }},
		}
		for _, s := range steps {
			if err := s.do(); err != nil {
				t.Fatalf("%s: %v", s.name, err)
			}
			check(s.name)
		}
		assertTOMLContent(t, p, doc)
	}
}

// @CNSA0422's file after 0.1.5239: novadesk's model table inside moshi-hook's
// block, before its fourteenth [[hooks]] (SessionEnd), and [secondary_model]
// with its pool after the block, where a novadesk before put them. The next
// write takes every one of them out of and from after the block, as it is,
// and puts them before its first comment; the block is the file's tail
// again, ending as moshi-hook wrote it. Nothing changes after that.
func TestNovaDeskTablesLeaveAnotherToolsRun(t *testing.T) {
	const own = "default_model = \"novadesk/a\"\n\n[providers.novadesk]\ntype = \"kimi\"\n"
	const model = "[models.\"novadesk/a\"]\nprovider = \"novadesk\"\nmax_context_size = 262144\n"
	const secondary = "[secondary_model]\ndefault_model = \"novadesk/a\"\n# mine\ndefault_effort = \"high\"\n"
	const pool = "[secondary_model.models]\n\"novadesk/a\" = \"high\"\n"
	last := strings.LastIndex(moshiBlock, "# moshi-hook:")
	if !strings.Contains(moshiBlock[last:], `event = "SessionEnd"`) {
		t.Fatal("the fixture's last [[hooks]] isn't SessionEnd")
	}
	split := own + "\n" + moshiBlock[:last] + model + "\n" + appended(moshiBlock[last:]) + secondary + "\n" + pool
	want := own + "\n" + model + "\n" + secondary + "\n" + pool + "\n" + moshiBlock
	given := []Table{{Name: `models."novadesk/a"`, KVs: []KV{{Path: "provider", Value: "novadesk"}, {Path: "max_context_size", Value: 262144}}}}
	lift := func(p string) error {
		return LiftTOMLTables(p, []string{"providers.novadesk", "secondary_model", "secondary_model.models"}, []string{`models."novadesk/`})
	}

	// the model tables' own write takes them out of the run, before it
	p := tmpFile(t, "config.toml", split)
	if err := SetTOMLTables(p, []string{`models."novadesk/`}, given); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); !strings.Contains(got, model+"\n"+moshiBlock[:last]) || !strings.HasPrefix(got, own+"\n"+model) {
		t.Fatalf("the model table isn't before the run:\n%s", got)
	}
	// and the lift takes the rest from after it
	if err := lift(p); err != nil {
		t.Fatal(err)
	}
	assertTOMLContent(t, p, want)

	// the lift alone, then a write, then both again: nothing moves
	p = tmpFile(t, "config.toml", split)
	if err := lift(p); err != nil {
		t.Fatal(err)
	}
	assertTOMLContent(t, p, want)
	for range 2 {
		if err := SetTOMLTables(p, []string{`models."novadesk/`}, given); err != nil {
			t.Fatal(err)
		}
		if err := lift(p); err != nil {
			t.Fatal(err)
		}
		if err := SetTOMLKey(p, "secondary_model", "default_effort", "high"); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, want)
	}
	// a new table goes before the whole run too
	if err := SetTOMLTable(p, "thinking", KV{Path: "enabled", Value: true}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); !strings.HasSuffix(got, "[thinking]\nenabled = true\n\n"+moshiBlock) {
		t.Fatalf("a new table isn't before the run:\n%s", got)
	}
}

// moshi-hook's jcode block is one [hooks] table between a begin and an end
// comment, and ends in a single newline (moshi-hook 0.4.69's literal
// bytes). novadesk's profile a novadesk before 0.1.5239 appended after it is
// lifted before it, and the file ends where the block does, with no blank
// line added: jcode's doctor compares that tail too.
func TestLiftKeepsASingleBlocksEnd(t *testing.T) {
	b, err := os.ReadFile("testdata/moshi-hook-0.4.69-jcode.toml")
	if err != nil {
		t.Fatal(err)
	}
	block := string(b)
	const pick = "[provider]\ndefault_provider = \"novadesk\"\ndefault_model = \"a\"\n\n"
	const profile = "[providers.novadesk]\ntype = \"openai-compatible\"\nbase_url = \"http://127.0.0.1:3425/v1\"\n"
	p := tmpFile(t, "config.toml", appended(pick+block)+profile)
	for range 2 {
		if err := LiftTOMLTables(p, []string{"provider", "providers.novadesk"}, []string{"providers.novadesk."}); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, pick+profile+"\n"+block)
	}
}

// A new array-table entry goes before another tool's block at the end too,
// as a table does, and the file keeps its ending.
func TestNewTOMLArrayEntryGoesBeforeAManagedTail(t *testing.T) {
	const head = "model = \"x\"\n"
	const entry = "[[models]]\nname = \"novadesk/a\"\nprovider = \"novadesk\"\n"
	for _, block := range []string{moshiBlock, pluginCCBlock} {
		p := tmpFile(t, "config.toml", head+"\n"+block)
		if err := SetTOMLArrayTables(p, "models", "provider", "novadesk", []string{entry}); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, head+"\n"+entry+"\n"+block)
		if err := SetTOMLArrayTables(p, "models", "provider", "novadesk", nil); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, head+"\n"+block)
		if err := SetTOMLArrayTable(p, "providers", "name", "novadesk", "[[providers]]\nname = \"novadesk\"\n"); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, head+"\n[[providers]]\nname = \"novadesk\"\n\n"+block)
		if err := DelTOMLArrayTable(p, "providers", "name", "novadesk"); err != nil {
			t.Fatal(err)
		}
		assertTOMLContent(t, p, head+"\n"+block)
	}
}
