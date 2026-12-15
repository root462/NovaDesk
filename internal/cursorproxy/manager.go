package cursorproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Status is the takeover's current state for the Agents page.
type Status struct {
	CA              CAState `json:"ca"`
	Integration     string  `json:"integration"` // disabled, enabled, degraded
	ProxyURL        string  `json:"proxyUrl,omitempty"`
	Port            int     `json:"port,omitempty"`
	SettingsApplied bool    `json:"settingsApplied"`
	Running         bool    `json:"running"`
	InstallCommand  string  `json:"installCommand,omitempty"`
}

type persisted struct {
	Enabled bool `json:"enabled"`
	Port    int  `json:"port,omitempty"`
}

func statePath() string { return filepath.Join(StateDir(), "state.json") }

func loadState() persisted {
	var s persisted
	b, err := os.ReadFile(statePath())
	if err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func saveState(s persisted) error {
	if err := os.MkdirAll(StateDir(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(statePath(), b, 0o600)
}

// Manager owns the Cursor takeover lifetime: CA trust, proxy, Cursor
// settings and local account.
type Manager struct {
	mu    sync.Mutex
	ca    *CA
	proxy *Proxy
}

// NewManager is a manager using ca.
func NewManager(ca *CA) *Manager { return &Manager{ca: ca} }

var (
	defaultOnce    sync.Once
	defaultManager *Manager
)

// Default is the takeover manager for this process. It is made on first
// use, after the environment (and a test's sandbox HOME) is in place.
func Default() *Manager {
	defaultOnce.Do(func() { defaultManager = NewManager(DefaultCA()) })
	return defaultManager
}

// Status reads the current state without changing anything.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{}
	caState, _ := m.ca.State()
	st.CA = caState
	if _, err := os.Stat(m.ca.CertFile()); err == nil {
		st.InstallCommand = m.ca.InstallCommand()
	}
	if m.proxy != nil {
		st.ProxyURL = m.proxy.URL()
		st.Port = m.proxy.Port()
		st.Running = st.ProxyURL != ""
	}
	st.SettingsApplied = st.Running && SettingsMatch(st.ProxyURL)
	switch {
	case st.Running && st.SettingsApplied:
		st.Integration = "enabled"
	case !st.Running && !st.SettingsApplied:
		st.Integration = "disabled"
	default:
		st.Integration = "degraded"
	}
	return st
}

// Wired reports whether the proxy is running and Cursor's settings point
// at it.
func (m *Manager) Wired() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proxy == nil {
		return false
	}
	url := m.proxy.URL()
	return url != "" && SettingsMatch(url)
}

// Enable makes sure the CA is trusted, starts the proxy, and points
// Cursor's settings and local account at it.
func (m *Manager) Enable() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.enableLocked()
}

func (m *Manager) enableLocked() error {
	if err := m.ca.Initialize(); err != nil {
		return err
	}
	if st, _ := m.ca.State(); st != CAReady {
		if err := m.ca.Trust(); err != nil {
			return err
		}
		if st, _ := m.ca.State(); st != CAReady {
			return fmt.Errorf("Cursor still doesn't trust NovaDesk's local certificate. Run: %s", m.ca.InstallCommand())
		}
	}
	fresh := m.proxy == nil
	if fresh {
		saved := loadState()
		p := NewProxy(m.ca, saved.Port)
		if _, err := p.Start(); err != nil {
			return err
		}
		m.proxy = p
		if err := saveState(persisted{Enabled: true, Port: p.Port()}); err != nil {
			p.Close()
			m.proxy = nil
			return err
		}
	} else if err := saveState(persisted{Enabled: true, Port: m.proxy.Port()}); err != nil {
		return err
	}
	url := m.proxy.URL()
	if err := InjectAccount(); err != nil {
		if fresh {
			m.stopLocked()
		}
		return err
	}
	if err := ApplySettings(url); err != nil {
		RestoreAccount()
		if fresh {
			m.stopLocked()
		}
		return err
	}
	return nil
}

// Disable restores Cursor's settings and account and stops the proxy.
func (m *Manager) Disable() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var errs []error
	if err := RestoreSettings(); err != nil {
		errs = append(errs, err)
	}
	if err := RestoreAccount(); err != nil {
		errs = append(errs, err)
	}
	m.stopLocked()
	return errors.Join(errs...)
}

// Suspend restores Cursor's settings and account and stops the proxy while
// novadesk quits, keeping takeover marked enabled so the next start
// connects it again.
func (m *Manager) Suspend() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var errs []error
	if err := RestoreSettings(); err != nil {
		errs = append(errs, err)
	}
	if err := RestoreAccount(); err != nil {
		errs = append(errs, err)
	}
	port := 0
	if m.proxy != nil {
		port = m.proxy.Port()
		m.proxy.Close()
		m.proxy = nil
	}
	st := loadState()
	if port != 0 {
		st.Port = port
	}
	st.Enabled = true
	if err := saveState(st); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (m *Manager) stopLocked() {
	port := 0
	if m.proxy != nil {
		port = m.proxy.Port()
		m.proxy.Close()
		m.proxy = nil
	}
	st := loadState()
	if port != 0 {
		st.Port = port
	}
	st.Enabled = false
	_ = saveState(st)
}

// Resume starts the proxy again when takeover was on before this process
// started and the CA is still trusted. It never opens a consent dialog.
func (m *Manager) Resume() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !loadState().Enabled {
		return nil
	}
	if st, _ := m.ca.State(); st != CAReady {
		return nil
	}
	return m.enableLocked()
}

// URL is the proxy's address while running, "" otherwise.
func (m *Manager) URL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proxy == nil {
		return ""
	}
	return m.proxy.URL()
}
