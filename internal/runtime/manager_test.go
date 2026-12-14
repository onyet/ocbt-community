package runtime

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"ocbt/internal/storage"
)

func writeTestTLS(certFile, keyFile string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return err
	}
	certOut, err := os.Create(certFile)
	if err != nil {
		return err
	}
	if err = pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		certOut.Close()
		return err
	}
	certOut.Close()
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyOut, err := os.Create(keyFile)
	if err != nil {
		return err
	}
	defer keyOut.Close()
	return pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})
}

func testManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	log, err := NewLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(store, log)
	if err != nil {
		t.Fatal(err)
	}
	m.SetHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	t.Cleanup(func() { m.Stop(); log.Close(); store.DB.Close() })
	return m
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return p
}

func TestLifecycleAndConcurrentStarts(t *testing.T) {
	m := testManager(t)
	port := freePort(t)
	if err := m.Configure(storage.Config{Host: "127.0.0.1", Port: port}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.Start(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatal(resp.Status)
	}
	if err := m.Configure(storage.Config{Host: "127.0.0.1", Port: freePort(t)}); err == nil {
		t.Fatal("configured active server")
	}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	connection, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
	if err == nil {
		connection.Close()
		t.Fatal("server still accepts connections after stop")
	}
	if m.State().Status != "stopped" {
		t.Fatal(m.State())
	}
}

func TestPortConflictRecoveryAndProof(t *testing.T) {
	m := testManager(t)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	if err := m.Configure(storage.Config{Host: "127.0.0.1", Port: port}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err == nil {
		t.Fatal("expected bind failure")
	}
	if m.State().Status != "error" || m.State().Error == "" {
		t.Fatal("missing error state")
	}
	l.Close()
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	m.RecordProof("127.0.0.1:5678")
	if m.State().Proof.Remote {
		t.Fatal("loopback incorrectly marked remote")
	}
	m.RecordProof("192.0.2.99:5678")
	if !m.State().Proof.Remote {
		t.Fatal("remote probe not recorded")
	}
	m.RecordProof("127.0.0.1:5678")
	if !m.State().Proof.Remote {
		t.Fatal("local probe erased remote proof")
	}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	if m.State().Proof != nil {
		t.Fatal("stale proof after restart")
	}
}

func TestImmediateStopReleasesListener(t *testing.T) {
	m := testManager(t)
	port := freePort(t)
	if err := m.Configure(storage.Config{Host: "127.0.0.1", Port: port}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if err := m.Start(); err != nil {
			t.Fatal(err)
		}
		if err := m.Stop(); err != nil {
			t.Fatal(err)
		}
		listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			t.Fatalf("iteration %d: port not released: %v", i, err)
		}
		listener.Close()
	}
}

func TestTLSServeSmoke(t *testing.T) {
	m := testManager(t)
	dir := t.TempDir()
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	if err := writeTestTLS(certFile, keyFile); err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	if err := m.Configure(storage.Config{Host: "127.0.0.1", Port: port}); err != nil {
		t.Fatal(err)
	}
	m.TLSCertFile = certFile
	m.TLSKeyFile = keyFile
	if !m.TLSEnabled() {
		t.Fatal("TLS should be enabled")
	}
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Get(fmt.Sprintf("https://127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatal(resp.Status)
	}
}
