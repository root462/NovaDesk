package gateway

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"github.com/root462/NovaDesk/internal/access"
	"github.com/root462/NovaDesk/internal/gwtool"
	"github.com/root462/NovaDesk/internal/mcpauth"
	"github.com/root462/NovaDesk/internal/plugin"
	"github.com/root462/NovaDesk/internal/provider"
	"github.com/root462/NovaDesk/internal/settings"
)

// OwnMCPPath lists the MCP servers novadesk serves itself (web search,
// image recognition, image generation, memory, the plugins' tools) that are on
// now, for an app that gives a model the Library's servers and wants
// novadesk's own beside them: the community chat page (ferock on Discord),
// which read only library.json. A server is listed while an agent that
// mounts it would get its tools to work: the search while plugins/search
// serves and something searches (canSearch), image recognition while a
// model sees (seer: not Off in Settings), image generation while a model
// draws (drawer: not Off), the plugin tools while plugins/tools serves
// and a plugin that is on gives a tool. Each is named as its own
// initialize names it, with its path on this gateway; nothing in it is a
// secret.
const OwnMCPPath = "/v1/novadesk/mcp"

// OwnMCP is one of novadesk's own MCP servers, as OwnMCPPath lists it.
type OwnMCP struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Path  string `json:"path"` // on this gateway, Streamable HTTP
}

// toolsOn is how many plugins that are on give a tool, from the note the
// host keeps (never starting it); a variable for tests.
var toolsOn = plugin.ToolsOn

// ownMCP are novadesk's own MCP servers that are on now.
func ownMCP() []OwnMCP {
	out := []OwnMCP{}
	if canSearch() {
		out = append(out, OwnMCP{"novadesk-web-search", "NovaDesk Web Search", SearchMCPPath})
	}
	if _, ok := seer(); ok {
		out = append(out, OwnMCP{"novadesk-vision", "NovaDesk Image Recognition", VisionMCPPath})
	}
	if _, ok := drawer(); ok {
		out = append(out, OwnMCP{imageServerName, "NovaDesk Image", ImageMCPPath})
	}
	// memory is always there: it needs no model
	out = append(out, OwnMCP{memoryServerName, "NovaDesk Memory", MemoryMCPPath})
	// and so are the sessions: it reads what Settings › Sessions allows
	out = append(out, OwnMCP{sessionsServerName, "NovaDesk Sessions", SessionsMCPPath})
	// and the settings, where this build has their tools
	if SettingsMCP != nil {
		out = append(out, OwnMCP{settingsServerName, "NovaDesk Settings", SettingsMCPPath})
	}
	// and the mailbox: channels the agents here write to each other in
	out = append(out, OwnMCP{mailboxServerName, "NovaDesk Mailbox", MailboxMCPPath})
	// and the artifacts: pages kept on this computer
	out = append(out, OwnMCP{artifactsServerName, "NovaDesk Artifacts", ArtifactsMCPPath})
	if gwtool.Served(gwtool.PluginTools) {
		// a note that can't be read says nothing: the server is listed,
		// and its tools/list tells
		if n, err := toolsOn(); err != nil || n > 0 {
			out = append(out, OwnMCP{"novadesk-tools", "NovaDesk Plugin Tools", ToolsMCPPath})
		}
	}
	return out
}

func (s *Server) ownMCPList(w http.ResponseWriter, r *http.Request) {
	// a gateway key held to some MCP servers is told of those alone
	who := access.Caller(r.Context())
	ss := slices.DeleteFunc(ownMCP(), func(o OwnMCP) bool { ok, _ := who.MCPServer(o.Name); return !ok })
	out := map[string]any{"servers": ss}
	// told only to whom mcpProxy lends the sign-ins
	if local(r) || sharedWith(r) {
		out["signedIn"] = signedInMCP(who)
	}
	writeJSON(w, 200, out)
}

// SignedInMCP is a server novadesk is signed in to, as OwnMCPPath lists it
// for an app that reads the Library's servers from library.json itself
// (the community chat page, plugins#873): it showed Signed in in the
// Library and failed to connect from the chat, which sent the server no
// sign-in. The app matches a Library entry by its name and its URL both
// (a sign-in to another URL under the same name is not that entry's) and,
// for a streamable HTTP entry, calls Path on this gateway, which carries
// novadesk's sign-in to the server (mcpProxy), as an agent is given it
// (library's through). Nothing in it is a credential: the token stays in
// novadesk, which renews it.
type SignedInMCP struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Path string `json:"path"`
}

// signedInMCP are the servers novadesk is signed in to that the caller's key
// may use.
func signedInMCP(who access.Identity) []SignedInMCP {
	out := []SignedInMCP{}
	for _, m := range mcpauth.Servers() {
		if ok, _ := who.MCPServer(m.Name); !ok {
			continue
		}
		if u, err := url.Parse(m.URL); err != nil || u.Scheme != "http" && u.Scheme != "https" {
			continue
		}
		out = append(out, SignedInMCP{Name: m.Name, URL: m.URL, Path: "/mcp/" + url.PathEscape(m.Name)})
	}
	return out
}

// OwnMCPTools are novadesk's own MCP servers that are on now, NovaDesk
// Browser beside them, each with the names of its tools, for the picker
// of the servers and tools a gateway key may use (wakaka on Discord). The
// plugin tools' server is listed with no tools when they can't be read:
// it can still be given whole.
func OwnMCPTools(ctx context.Context) []OwnMCPServer {
	out := []OwnMCPServer{}
	for _, o := range ownMCP() {
		s := OwnMCPServer{Name: o.Name, Title: o.Title}
		switch o.Name {
		case "novadesk-web-search":
			s.Tools = []string{searchMCPTool, fetchMCPTool}
		case "novadesk-vision":
			s.Tools = []string{visionMCPTool}
		case imageServerName:
			s.Tools = []string{GenerateImageTool, GenerateVideoTool, GenerationResultTool}
		case memoryServerName:
			s.Tools = []string{memorySearchTool, memorySaveTool, memoryForgetTool, memoryContextTool}
		case sessionsServerName:
			s.Tools = []string{sessionsSearchTool, sessionsReadTool}
		case settingsServerName:
			s.Tools = settingsToolNames()
		case mailboxServerName:
			s.Tools = []string{mailboxListTool, mailboxPostTool, mailboxReadTool, mailboxWaitTool}
		case artifactsServerName:
			s.Tools = []string{artifactPublishTool, artifactReadTool, artifactListTool, artifactOpenTool, artifactShareTool, artifactDeleteTool}
		case "novadesk-tools":
			ts, _ := servedTools(ctx)
			for _, t := range ts {
				s.Tools = append(s.Tools, t.name)
			}
		}
		out = append(out, s)
	}
	return append(out, OwnMCPServer{Name: "novadesk-browser", Title: "NovaDesk Browser", Tools: []string{"browser"}})
}

// OwnMCPServer is one of novadesk's own MCP servers with its tools' names.
type OwnMCPServer struct {
	Name  string   `json:"name"`
	Title string   `json:"title"`
	Tools []string `json:"tools"`
}

// OwnToolDead is whether tool, at novadesk's own route (SearchMCPPath,
// VisionMCPPath, ImageMCPPath), can only answer now with how to set it
// up: web_search while nothing here searches, analyze_image while no
// model sees, generate_image while none draws. One the user turned off
// (Plugins › Built-in, Settings › Models › Images) is not: it says it
// is off, as they chose. The other tools of the same servers (web_fetch,
// the video tools) answer either way. The hub gives a Remote novadesk's
// copy of a dead one in its place (library/bridge_mcp.go): Norcleeh's
// agents took the local web_search over the copy of the novadesk in their
// container that searches.
func OwnToolDead(route, tool string) bool {
	switch {
	case route == SearchMCPPath && tool == searchMCPTool:
		return searchServed() && !canSearch()
	case route == VisionMCPPath && tool == visionMCPTool:
		_, ok := seer()
		return !ok && provider.HeldSettings().Vision != "off"
	case route == ImageMCPPath && tool == GenerateImageTool:
		_, ok := drawer()
		return !ok && settings.Shared().ImageGen != "off"
	}
	return false
}

// ownDeadable are the route and tool of each one OwnToolDead can find
// dead.
var ownDeadable = [][2]string{{SearchMCPPath, searchMCPTool}, {VisionMCPPath, visionMCPTool}, {ImageMCPPath, GenerateImageTool}}

// OwnDeadTools are the tools at novadesk's own route that OwnToolDead
// finds dead now, for the Library's page to say a Remote novadesk's router
// gives its copy of them.
func OwnDeadTools(route string) []string {
	var out []string
	for _, rt := range ownDeadable {
		if rt[0] == route && OwnToolDead(rt[0], rt[1]) {
			out = append(out, rt[1])
		}
	}
	return out
}

// OwnDeadState is which of OwnToolDead's tools are dead now, for the
// hub's Version: a change gives its clients the list again.
func OwnDeadState() string {
	b := []byte("000")
	for i, rt := range ownDeadable {
		if OwnToolDead(rt[0], rt[1]) {
			b[i] = '1'
		}
	}
	return string(b)
}

// OwnUnready is why novadesk's own server name (NovaDesk Web Search, NovaDesk
// Image Recognition, NovaDesk Image) can't answer yet, in English for the
// Library's Discover to say on its row: "" while ownMCP lists it, and for
// any other name. Its tools answer all the same, with how to set it up
// (matrix0487 on Discord: all three in Discover, never a dead tool).
func OwnUnready(name string) string {
	switch name {
	case "novadesk-web-search":
		switch {
		case canSearch():
			return ""
		case !searchServed():
			return "Web search is off in Plugins › Built-in: its tools say so until it is turned on"
		}
		return "Nothing searches yet: add a search API in Settings › Models › Web search, or a provider that can search. Until then its tools say so"
	case "novadesk-vision":
		if _, ok := seer(); ok {
			return ""
		}
		if provider.HeldSettings().Vision == "off" {
			return "Image recognition is off in Settings › Models › Images: its tool says so until a model is picked there"
		}
		return "No model that sees images is set up yet: it reads images once a provider with one is added, and says so until then"
	case imageServerName:
		if _, ok := drawer(); ok {
			return ""
		}
		if settings.Shared().ImageGen == "off" {
			return "Image generation is off in Settings › Models › Images: its tools say so until a model is picked there"
		}
		return "No model that draws images is set up yet: it draws once a provider with an image model is added, and says so until then"
	}
	return ""
}
