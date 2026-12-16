package cursor

import (
	"sync"
	"time"

	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
)

// transportRoute is where one Cursor agent turn runs: locally through
// NovaDesk's gateway (a NovaDesk model) or on Cursor's real backend (an
// official model of a signed-in Cursor account).
type transportRoute int

const (
	routeUnknown transportRoute = iota
	routeLocal
	routeUpstream
)

type routeEntry struct {
	route transportRoute
	ready chan struct{}
}

type routeTable struct {
	mu sync.Mutex
	m  map[string]*routeEntry
}

var routes = &routeTable{m: map[string]*routeEntry{}}

func (t *routeTable) entry(id string) *routeEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.m[id]
	if e == nil {
		e = &routeEntry{ready: make(chan struct{})}
		t.m[id] = e
	}
	return e
}

// set fixes a request's route on its first call; later calls keep it.
func (t *routeTable) set(id string, r transportRoute) {
	e := t.entry(id)
	t.mu.Lock()
	if e.route == routeUnknown {
		e.route = r
		close(e.ready)
	}
	t.mu.Unlock()
}

func (t *routeTable) lookup(id string) (transportRoute, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.m[id]; e != nil && e.route != routeUnknown {
		return e.route, true
	}
	return routeUnknown, false
}

// wait blocks until the turn's first BidiAppend set its route, or d passes.
func (t *routeTable) wait(id string, d time.Duration) transportRoute {
	e := t.entry(id)
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-e.ready:
		t.mu.Lock()
		defer t.mu.Unlock()
		return e.route
	case <-timer.C:
		return routeUnknown
	}
}

// runModelID is the model a RunRequest selects, "" for other messages.
func runModelID(msg *agentv1.AgentClientMessage) string {
	rr := msg.GetRunRequest()
	if rr == nil {
		return ""
	}
	if rr.RequestedModel != nil && rr.RequestedModel.ModelId != "" {
		return rr.RequestedModel.ModelId
	}
	if rr.ModelDetails != nil {
		return rr.ModelDetails.ModelId
	}
	return ""
}

// isLocalModel reports whether id is one NovaDesk advertised to Cursor: its
// hash or, for a forgiving client, NovaDesk's own catalog id.
func isLocalModel(id string) bool {
	_, ok := Lookup(id)
	return ok
}
