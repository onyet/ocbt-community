package runtime

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"ocbt/internal/storage"
)

type Proof struct {
	IP     string    `json:"ip"`
	Time   time.Time `json:"time"`
	Remote bool      `json:"remote"`
}

type State struct {
	Status    string         `json:"status"`
	Config    storage.Config `json:"config"`
	StartedAt *time.Time     `json:"startedAt"`
	Error     string         `json:"error"`
	Proof     *Proof         `json:"proof"`
}

type Manager struct {
	op       sync.Mutex
	mu       sync.Mutex
	store    *storage.Store
	Log      *Log
	state    State
	server   *http.Server
	listener net.Listener
	handler  http.Handler
	// Optional TLS material from CLI flags; when both set, Start uses ServeTLS.
	TLSCertFile string
	TLSKeyFile  string
}

func NewManager(store *storage.Store, log *Log) (*Manager, error) {
	c, err := store.Config()
	if err != nil {
		return nil, err
	}
	return &Manager{store: store, Log: log, state: State{Status: "stopped", Config: c}}, nil
}

// SetHandler is called once before the manager is exposed to clients.
func (m *Manager) SetHandler(h http.Handler) { m.handler = h }

// StoreDB exposes the underlying SQLite handle for control-only operations such as backup.
func (m *Manager) StoreDB() *sql.DB { return m.store.DB }

// Store exposes the store itself for operations that must reopen the database (live restore).
func (m *Manager) Store() *storage.Store { return m.store }

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.state
	if s.Proof != nil {
		p := *s.Proof
		s.Proof = &p
	}
	return s
}

func (m *Manager) Configure(c storage.Config) error {
	m.op.Lock()
	defer m.op.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server != nil {
		return fmt.Errorf("hentikan server sebelum mengganti konfigurasi")
	}
	if err := m.store.SaveConfig(c); err != nil {
		return err
	}
	m.state.Config = c
	m.state.Error = ""
	m.state.Status = "stopped"
	m.state.Proof = nil
	m.Log.Add("INFO", fmt.Sprintf("Konfigurasi disimpan: %s:%d", c.Host, c.Port))
	return nil
}

func (m *Manager) Start() error { m.op.Lock(); defer m.op.Unlock(); return m.start() }

func (m *Manager) start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server != nil {
		return nil
	}
	c := m.state.Config
	network := "tcp6"
	if net.ParseIP(c.Host).To4() != nil {
		network = "tcp4"
	}
	listener, err := net.Listen(network, net.JoinHostPort(c.Host, strconv.Itoa(c.Port)))
	if err != nil {
		m.state.Status = "error"
		m.state.Error = err.Error()
		m.Log.Add("ERROR", "Server gagal dimulai: "+err.Error())
		return err
	}
	srv := &http.Server{Handler: m.handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 16}
	now := time.Now().UTC()
	m.server = srv
	m.listener = listener
	m.state.Status = "running"
	m.state.Error = ""
	m.state.StartedAt = &now
	m.state.Proof = nil
	useTLS := m.TLSCertFile != "" && m.TLSKeyFile != ""
	if useTLS {
		m.Log.Add("INFO", fmt.Sprintf("Server aplikasi TLS aktif pada %s", listener.Addr()))
	} else {
		m.Log.Add("INFO", fmt.Sprintf("Server aplikasi aktif pada %s", listener.Addr()))
	}
	go func() {
		var err error
		if useTLS {
			err = srv.ServeTLS(listener, m.TLSCertFile, m.TLSKeyFile)
		} else {
			err = srv.Serve(listener)
		}
		if err != nil && err != http.ErrServerClosed {
			m.mu.Lock()
			if m.server == srv {
				m.server = nil
				m.listener = nil
				m.state.Status = "error"
				m.state.Error = err.Error()
				m.state.StartedAt = nil
			}
			m.mu.Unlock()
			m.Log.Add("ERROR", "Server berhenti: "+err.Error())
		}
	}()
	return nil
}

// TLSEnabled reports whether the manager will serve HTTPS.
func (m *Manager) TLSEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.TLSCertFile != "" && m.TLSKeyFile != ""
}

func (m *Manager) Stop() error { m.op.Lock(); defer m.op.Unlock(); return m.stop() }

func (m *Manager) stop() error {
	m.mu.Lock()
	srv := m.server
	listener := m.listener
	if srv == nil {
		m.state.Status = "stopped"
		m.state.Error = ""
		m.mu.Unlock()
		return nil
	}
	m.state.Status = "stopping"
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := srv.Shutdown(ctx)
	// Shutdown may run before Serve registers the listener.
	if listener != nil {
		_ = listener.Close()
	}
	if err != nil {
		_ = srv.Close()
		m.Log.Add("WARN", "Koneksi ditutup setelah batas penghentian")
	}
	m.mu.Lock()
	m.server = nil
	m.listener = nil
	m.state.Status = "stopped"
	m.state.StartedAt = nil
	m.state.Proof = nil
	m.mu.Unlock()
	m.Log.Add("INFO", "Server aplikasi dihentikan. Control Center tetap aktif.")
	return err
}

func (m *Manager) Restart() error {
	m.op.Lock()
	defer m.op.Unlock()
	if err := m.stop(); err != nil {
		return err
	}
	return m.start()
}

func (m *Manager) RecordProof(remoteAddr string) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return
	}
	remote := !ip.IsLoopback()
	addresses, _ := Addresses("", 0, false)
	for _, a := range addresses {
		if ip.Equal(net.ParseIP(a.IP)) {
			remote = false
		}
	}
	m.mu.Lock()
	// Local probes must not erase the most recent successful remote proof.
	if m.state.Status != "running" {
		m.mu.Unlock()
		return
	}
	if remote || m.state.Proof == nil || !m.state.Proof.Remote {
		m.state.Proof = &Proof{host, time.Now().UTC(), remote}
	}
	m.mu.Unlock()
	if remote {
		m.Log.Add("INFO", "Tes akses berhasil dari perangkat lain: "+host)
	}
}
