package plugin

import (
	"strings"
	"testing"
)

func TestParseLink(t *testing.T) {
	good := map[string]string{
		"novadesk://plugin?name=%40novadesk-community%2Fopencode-zed-auth":     "@novadesk-community/opencode-zed-auth",
		"novadesk://plugin?name=@novadesk-community/opencode-zed-auth":         "@novadesk-community/opencode-zed-auth",
		"NOVADESK://Plugin?name=opencode-foo":                                "opencode-foo",
		"novadesk:plugin?name=opencode-foo":                                  "opencode-foo",
		"novadesk:///plugin?name=opencode-foo":                               "opencode-foo",
		"  novadesk://plugin/?name=a.b_c~d-e  ":                              "a.b_c~d-e",
		"novadesk://plugin?name=github%3Amiaocell%2Fnovadesk-doubao-work-auth": "github:miaocell/novadesk-doubao-work-auth",
		"novadesk://plugin?name=github:Owner/My.Plugin_1":                    "github:Owner/My.Plugin_1",
	}
	for link, want := range good {
		got, err := ParseLink(link)
		if err != nil || got != want {
			t.Errorf("ParseLink(%q) = %q, %v; want %q", link, got, err, want)
		}
		if !IsLink(link) {
			t.Errorf("IsLink(%q) = false", link)
		}
	}
	// a link names an npm package or github:owner/repo and nothing else:
	// no version, ref, path, other git host, URL, upper-case npm name or
	// anything npm or GitHub wouldn't take
	bad := []string{
		"novadesk://plugin",
		"novadesk://plugin?name=",
		"novadesk://plugin?name=opencode-foo@1.2.3",
		"novadesk://plugin?name=opencode-foo%40latest",
		"novadesk://plugin?name=..%2F..%2Fetc",
		"novadesk://plugin?name=%2Ftmp%2Fevil",
		"novadesk://plugin?name=.%2Fevil",
		"novadesk://plugin?name=C%3A%5Cevil",
		"novadesk://plugin?name=github%3Aowner%2Frepo%23main",
		"novadesk://plugin?name=github%3Aowner%2Frepo%401.0.0",
		"novadesk://plugin?name=github%3Aowner%2Frepo.git",
		"novadesk://plugin?name=github%3Aowner%2Frepo%2Fsub",
		"novadesk://plugin?name=github%3A..%2Frepo",
		"novadesk://plugin?name=github%3Aowner%2F..",
		"novadesk://plugin?name=github%3Aowner%2F.",
		"novadesk://plugin?name=github%3Aowner",
		"novadesk://plugin?name=GITHUB%3Aowner%2Frepo",
		"novadesk://plugin?name=gitlab%3Aowner%2Frepo",
		"novadesk://plugin?name=owner%2Frepo",
		"novadesk://plugin?name=https%3A%2F%2Fevil.example%2Fx.tgz",
		"novadesk://plugin?name=file%3A%2F%2F%2Ftmp%2Fx",
		"novadesk://plugin?name=OpenCode-Foo",
		"novadesk://plugin?name=.hidden",
		"novadesk://plugin?name=_under",
		"novadesk://plugin?name=%40scope%2F",
		"novadesk://plugin?name=%40%2Fx",
		"novadesk://plugin?name=a%20b",
		"novadesk://plugin?name=a%0Ab",
		"novadesk://plugin?name=" + strings.Repeat("a", 215),
	}
	for _, link := range bad {
		if got, err := ParseLink(link); err == nil {
			t.Errorf("ParseLink(%q) = %q, want an error", link, got)
		}
		if !IsLink(link) {
			t.Errorf("IsLink(%q) = false: a bad plugin link is still one, for the dialog to say why", link)
		}
	}
	for _, link := range []string{"novadesk://import?preset=deepseek", "https://plugin?name=x", "novadesk://plugins?name=x", "ccswitch://plugin?name=x"} {
		if IsLink(link) {
			t.Errorf("IsLink(%q) = true", link)
		}
		if _, err := ParseLink(link); err == nil {
			t.Errorf("ParseLink(%q) took it", link)
		}
	}
	if !NPMName(strings.Repeat("a", 214)) || NPMName(strings.Repeat("a", 215)) {
		t.Error("npm's 214-character limit")
	}
	if !GitHubSpec("github:miaocell/novadesk-doubao-work-auth") || GitHubSpec("github:miaocell/novadesk-doubao-work-auth#main") {
		t.Error("GitHubSpec check")
	}
	if !LinkName("@novadesk-community/opencode-zed-auth") || !LinkName("github:miaocell/novadesk-doubao-work-auth") || LinkName("gitlab:a/b") {
		t.Error("LinkName check")
	}
}
