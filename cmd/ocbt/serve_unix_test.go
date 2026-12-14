//go:build !windows

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func writeSelfSigned(t *testing.T, dir string) (certPath, keyPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "ocbt-test"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPath, keyPath = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}

// serveUntilSignal starts `ocbt serve`, runs check once the control file exists,
// then delivers SIGTERM and requires a clean shutdown that removes the control file.
func serveUntilSignal(t *testing.T, dir string, extra []string, check func(controlURL, token string)) {
	t.Helper()
	controlPort := freePort(t)
	args := append([]string{"serve", "--data-dir", dir, "--control-port", fmt.Sprint(controlPort), "--no-browser"}, extra...)
	done := make(chan error, 1)
	go func() { done <- run(args) }()
	info := filepath.Join(dir, "control.json")
	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(info); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("run exited early: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("control.json never appeared")
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond) // let signal.NotifyContext register
	raw, err := os.ReadFile(info)
	if err != nil {
		t.Fatal(err)
	}
	var rf runtimeFile
	if err = json.Unmarshal(raw, &rf); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(info); err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("control.json mode = %v err=%v, want 0600", st.Mode().Perm(), err)
	}
	check(rf.URL, rf.Token)
	if err = syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err != nil {
			t.Fatalf("shutdown returned %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	if _, err = os.Stat(info); !os.IsNotExist(err) {
		t.Fatalf("control.json must be removed on shutdown, stat err=%v", err)
	}
}

func TestServeStartsAndShutsDownOnSignal(t *testing.T) {
	dir := t.TempDir()
	appPort := freePort(t)
	serveUntilSignal(t, dir, []string{"--host", "127.0.0.1", "--port", fmt.Sprint(appPort)}, func(controlURL, token string) {
		res, err := http.Get(controlURL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("control API without token = %d, want 401", res.StatusCode)
		}
		req, _ := http.NewRequest("GET", controlURL+"/api/status", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("control API with token = %d, want 200", res.StatusCode)
		}
		health, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", appPort))
		if err != nil {
			t.Fatal(err)
		}
		health.Body.Close()
		if health.StatusCode != http.StatusOK {
			t.Fatalf("app /healthz = %d", health.StatusCode)
		}
	})
	// The data directory lock must be released so a restore can run afterwards.
	if err := run([]string{"restore", "--data-dir", dir, "--file", filepath.Join(dir, "missing.zip")}); err == nil || err.Error() == "" {
		t.Fatal("restore of a missing archive must fail, but not because of the lock")
	}
}

func TestServeWithTLSOnlyAnswersHTTPS(t *testing.T) {
	dir := t.TempDir()
	cert, key := writeSelfSigned(t, dir)
	appPort := freePort(t)
	serveUntilSignal(t, dir, []string{"--host", "127.0.0.1", "--port", fmt.Sprint(appPort), "--tls-cert", cert, "--tls-key", key}, func(string, string) {
		client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
		res, err := client.Get(fmt.Sprintf("https://127.0.0.1:%d/healthz", appPort))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK || res.TLS == nil {
			t.Fatalf("https healthz = %d tls=%v", res.StatusCode, res.TLS != nil)
		}
		plain, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", appPort))
		if err == nil {
			plain.Body.Close()
			if plain.StatusCode == http.StatusOK {
				t.Fatal("plain HTTP must not be served on the TLS port")
			}
		}
	})
}
