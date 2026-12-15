package cursor

import (
	"context"
	"sync"
	"time"

	"github.com/root462/NovaDesk/internal/cursorproto"
	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"google.golang.org/protobuf/proto"
)

var continuationIdle = 2 * time.Second

type sessionRegistry struct {
	mu sync.Mutex
	m  map[string]*session
}

var sessions = &sessionRegistry{m: map[string]*session{}}

func (r *sessionRegistry) getOrCreate(id string) *session {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.m[id]; s != nil {
		return s
	}
	s := newSession(id, r)
	r.m[id] = s
	return s
}

func (r *sessionRegistry) remove(s *session) {
	r.mu.Lock()
	if r.m[s.id] == s {
		delete(r.m, s.id)
	}
	r.mu.Unlock()
}

type cmdKind int

const (
	cmdMessage cmdKind = iota
	cmdDisconnect
)

type sessionCmd struct {
	kind cmdKind
	msg  *agentv1.AgentClientMessage
}

type session struct {
	id   string
	reg  *sessionRegistry
	cmd  chan sessionCmd
	done chan struct{}

	mu      sync.Mutex
	frames  [][]byte
	subs    map[int]chan []byte
	nextSub int
	closed  bool

	seqMu   sync.Mutex
	nextSeq int64
	pending map[int64]*agentv1.AgentClientMessage
}

func newSession(id string, reg *sessionRegistry) *session {
	s := &session{
		id: id, reg: reg, cmd: make(chan sessionCmd, 256), done: make(chan struct{}),
		subs: map[int]chan []byte{}, pending: map[int64]*agentv1.AgentClientMessage{},
	}
	go s.dispatch()
	return s
}

// subscribe returns the frames emitted so far and a channel for new ones.
func (s *session) subscribe() (int, [][]byte, chan []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	history := make([][]byte, len(s.frames))
	copy(history, s.frames)
	ch := make(chan []byte, 1024)
	if s.closed {
		close(ch)
		return -1, history, ch
	}
	id := s.nextSub
	s.nextSub++
	s.subs[id] = ch
	return id, history, ch
}

func (s *session) unsubscribe(id int) {
	if id < 0 {
		return
	}
	s.mu.Lock()
	if ch, ok := s.subs[id]; ok {
		delete(s.subs, id)
		close(ch)
	}
	s.mu.Unlock()
}

func (s *session) emitFrame(frame []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.frames = append(s.frames, frame)
	for _, ch := range s.subs {
		ch <- frame
	}
	return true
}

func (s *session) emitMessage(m *agentv1.AgentServerMessage) bool {
	if m == nil {
		return true
	}
	b, err := cursorproto.EncodeMessage(m)
	if err != nil {
		return false
	}
	return s.emitFrame(b)
}

func (s *session) finishFrame(frame []byte) {
	s.mu.Lock()
	if !s.closed {
		s.frames = append(s.frames, frame)
		for _, ch := range s.subs {
			ch <- frame
		}
		s.closed = true
		for id, ch := range s.subs {
			close(ch)
			delete(s.subs, id)
		}
	}
	s.mu.Unlock()
	s.reg.remove(s)
	select {
	case <-s.done:
	default:
		close(s.done)
	}
}

func (s *session) finishSuccess() { s.finishFrame(cursorproto.EncodeEndStream()) }

func (s *session) finishError(code, message string) {
	s.finishFrame(cursorproto.EncodeErrorEndStream(code, message))
}

func (s *session) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// appendMsg queues a BidiAppend by its append sequence number.
func (s *session) appendMsg(seq int64, msg *agentv1.AgentClientMessage) {
	s.seqMu.Lock()
	if seq < s.nextSeq {
		s.seqMu.Unlock()
		return
	}
	if _, dup := s.pending[seq]; dup {
		s.seqMu.Unlock()
		return
	}
	s.pending[seq] = msg
	var ready []*agentv1.AgentClientMessage
	for {
		m, ok := s.pending[s.nextSeq]
		if !ok {
			break
		}
		delete(s.pending, s.nextSeq)
		s.nextSeq++
		ready = append(ready, m)
	}
	s.seqMu.Unlock()
	for _, m := range ready {
		if s.isClosed() {
			return
		}
		s.cmd <- sessionCmd{kind: cmdMessage, msg: m}
	}
}

// Disconnect is called when the RunSSE subscriber goes away.
func (s *session) Disconnect() {
	if s.isClosed() {
		return
	}
	select {
	case s.cmd <- sessionCmd{kind: cmdDisconnect}:
	default:
	}
}

type runOutcome struct {
	err       error
	cancelled bool
}

type runCtl struct {
	cancel context.CancelFunc
	done   chan runOutcome
	mu     sync.Mutex
	execs  map[uint32]chan execEvent
	ints   map[uint32]chan *agentv1.InteractionResponse
}

type execEvent struct {
	msg   *agentv1.ExecClientMessage
	close bool
	err   string
}

func newRunCtl(parent context.Context) *runCtl {
	ctx, cancel := context.WithCancel(parent)
	c := &runCtl{
		cancel: cancel, done: make(chan runOutcome, 1),
		execs: map[uint32]chan execEvent{}, ints: map[uint32]chan *agentv1.InteractionResponse{},
	}
	_ = ctx
	return c
}

func (c *runCtl) registerExec(id uint32) chan execEvent {
	ch := make(chan execEvent, 64)
	c.mu.Lock()
	c.execs[id] = ch
	c.mu.Unlock()
	return ch
}

func (c *runCtl) unregisterExec(id uint32) {
	c.mu.Lock()
	delete(c.execs, id)
	c.mu.Unlock()
}

func (c *runCtl) deliverExec(m *agentv1.ExecClientMessage) {
	c.mu.Lock()
	ch := c.execs[m.Id]
	c.mu.Unlock()
	if ch != nil {
		ch <- execEvent{msg: m}
	}
}

func (c *runCtl) deliverControl(m *agentv1.ExecClientControlMessage) {
	ev := execEvent{}
	switch x := m.Message.(type) {
	case *agentv1.ExecClientControlMessage_StreamClose:
		ev.close = true
		ev.msg = &agentv1.ExecClientMessage{Id: x.StreamClose.Id}
	case *agentv1.ExecClientControlMessage_Throw:
		ev.err = x.Throw.Error
		ev.msg = &agentv1.ExecClientMessage{Id: x.Throw.Id}
	default:
		return
	}
	id := ev.msg.Id
	c.mu.Lock()
	ch := c.execs[id]
	c.mu.Unlock()
	if ch != nil {
		ch <- ev
	}
}

func (c *runCtl) registerInteraction(id uint32) chan *agentv1.InteractionResponse {
	ch := make(chan *agentv1.InteractionResponse, 1)
	c.mu.Lock()
	c.ints[id] = ch
	c.mu.Unlock()
	return ch
}

func (c *runCtl) unregisterInteraction(id uint32) {
	c.mu.Lock()
	delete(c.ints, id)
	c.mu.Unlock()
}

func (c *runCtl) deliverInteraction(m *agentv1.InteractionResponse) {
	c.mu.Lock()
	ch := c.ints[m.Id]
	c.mu.Unlock()
	if ch != nil {
		select {
		case ch <- m:
		default:
		}
	}
}

func (s *session) dispatch() {
	var active *runCtl
	var lastReq *agentv1.AgentRunRequest
	var runDone <-chan runOutcome
	var timer *time.Timer
	var timerC <-chan time.Time
	start := func(req *agentv1.AgentRunRequest) bool {
		lastReq = req
		r, err := startRun(s, req)
		if err != nil {
			s.finishError("invalid_argument", err.Error())
			return false
		}
		active, runDone = r, r.done
		return true
	}
	for {
		select {
		case <-s.done:
			if active != nil {
				active.cancel()
			}
			return
		case cmd := <-s.cmd:
			if timer != nil {
				timer.Stop()
				timer, timerC = nil, nil
			}
			if cmd.kind == cmdDisconnect {
				if active != nil {
					active.cancel()
				}
				s.finishSuccess()
				return
			}
			m := cmd.msg
			if m == nil || m.Message == nil {
				continue
			}
			switch msg := m.Message.(type) {
			case *agentv1.AgentClientMessage_RunRequest:
				if active != nil {
					active.cancel()
				}
				if !start(msg.RunRequest) {
					return
				}
			case *agentv1.AgentClientMessage_ExecClientMessage:
				if active != nil {
					active.deliverExec(msg.ExecClientMessage)
				}
			case *agentv1.AgentClientMessage_ExecClientControlMessage:
				if active != nil {
					active.deliverControl(msg.ExecClientControlMessage)
				}
			case *agentv1.AgentClientMessage_InteractionResponse:
				if active != nil {
					active.deliverInteraction(msg.InteractionResponse)
				}
			case *agentv1.AgentClientMessage_ConversationAction:
				switch msg.ConversationAction.Action.(type) {
				case *agentv1.ConversationAction_CancelAction:
					if active != nil {
						active.cancel()
					}
				case *agentv1.ConversationAction_UserMessageAction:
					if active == nil && lastReq != nil {
						req := proto.Clone(lastReq).(*agentv1.AgentRunRequest)
						req.Action = msg.ConversationAction
						req.ConversationState = nil
						if !start(req) {
							return
						}
					}
				}
			case *agentv1.AgentClientMessage_ClientHeartbeat:
				s.emitMessage(heartbeatEvent())
			}
		case out := <-runDone:
			runDone = nil
			active = nil
			if out.cancelled {
				s.finishError("canceled", "run was cancelled")
				return
			}
			if out.err != nil {
				s.finishError("unavailable", out.err.Error())
				return
			}
			timer = time.NewTimer(continuationIdle)
			timerC = timer.C
		case <-timerC:
			s.finishSuccess()
			return
		}
	}
}
