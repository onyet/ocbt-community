package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"ocbt/internal/academic"
	"ocbt/internal/announcement"
	"ocbt/internal/attempt"
	"ocbt/internal/backup"
	"ocbt/internal/control"
	"ocbt/internal/dashboard"
	examdomain "ocbt/internal/exam"
	"ocbt/internal/identity"
	"ocbt/internal/lms"
	"ocbt/internal/media"
	"ocbt/internal/print"
	app "ocbt/internal/runtime"
	"ocbt/internal/storage"
	"ocbt/web"
)

var version = "0.1.0-dev"

type runtimeFile struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "OCBT:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "dashboard"
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		command = args[0]
		args = args[1:]
	}
	if command == "version" {
		fmt.Println("OCBT Community", version)
		return nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	dir := flags.String("data-dir", filepath.Join(base, "ocbt"), "Direktori database, konfigurasi dan log")
	port := flags.Int("control-port", 8090, "Port Control Center (loopback)")
	host := flags.String("host", "", "Override alamat bind server aplikasi")
	appPort := flags.Int("port", 0, "Override port aplikasi")
	tlsCert := flags.String("tls-cert", "", "Path sertifikat TLS (PEM) untuk server aplikasi")
	tlsKey := flags.String("tls-key", "", "Path kunci privat TLS (PEM) untuk server aplikasi")
	noBrowser := flags.Bool("no-browser", false, "Jangan buka browser secara otomatis")
	restoreFile := flags.String("file", "", "Path arsip zip untuk perintah restore")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), "OCBT Community\n\nPerintah: dashboard (default), serve, status, start, stop, restart, restore, doctor, version\n\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("argumen tidak dikenal: %v", flags.Args())
	}
	if command == "doctor" {
		addresses, err := app.Addresses("0.0.0.0", 8080, false)
		if err != nil {
			return err
		}
		out, _ := json.MarshalIndent(map[string]any{"platform": runtime.GOOS + "/" + runtime.GOARCH, "addresses": addresses, "note": "IP ditemukan; keterjangkauan LAN perlu diuji dari perangkat lain."}, "", "  ")
		fmt.Println(string(out))
		return nil
	}
	absolute, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	*dir = absolute
	if command == "status" || command == "start" || command == "stop" || command == "restart" {
		return client(command, *dir)
	}
	if command == "restore" {
		if strings.TrimSpace(*restoreFile) == "" {
			return fmt.Errorf("restore membutuhkan --file path/ke/backup.zip")
		}
		lock := flock.New(filepath.Join(*dir, "instance.lock"))
		locked, err := lock.TryLock()
		if err != nil {
			return err
		}
		if !locked {
			return fmt.Errorf("hentikan instance OCBT terlebih dahulu (ocbt stop / tutup dashboard) sebelum restore")
		}
		defer lock.Close()
		result, err := backup.Restore(*dir, *restoreFile)
		if result.Message != "" {
			fmt.Println(result.Message)
		}
		if err != nil {
			return err
		}
		if result.NeedsRestart {
			fmt.Println("Jalankan ulang: ocbt dashboard --data-dir", *dir)
		}
		return nil
	}
	if command != "dashboard" && command != "serve" {
		return fmt.Errorf("perintah tidak dikenal: %s", command)
	}
	if *port < 1024 || *port > 65535 {
		return fmt.Errorf("control-port harus antara 1024 dan 65535")
	}
	if err := os.MkdirAll(*dir, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(*dir, "media"), 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(*dir, "files"), 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(*dir, "backups"), 0700); err != nil {
		return err
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		return fmt.Errorf("tls-cert dan tls-key harus diisi bersamaan")
	}
	lock := flock.New(filepath.Join(*dir, "instance.lock"))
	locked, err := lock.TryLock()
	if err != nil {
		return err
	}
	if !locked {
		return fmt.Errorf("direktori data sedang digunakan; gunakan 'ocbt status' untuk instance aktif")
	}
	defer lock.Close()
	log, err := app.NewLog(*dir)
	if err != nil {
		return err
	}
	defer log.Close()
	store, err := storage.Open(*dir)
	if err != nil {
		return err
	}
	defer store.DB.Close()
	manager, err := app.NewManager(store, log)
	if err != nil {
		return err
	}
	if *tlsCert != "" {
		manager.TLSCertFile = *tlsCert
		manager.TLSKeyFile = *tlsKey
	}
	identities := identity.New(store.DB)
	identities.SetDataDir(*dir)
	academics := academic.New(store.DB, *dir)
	exams := examdomain.New(store.DB)
	attempts := attempt.New(store.DB)
	dashboards := dashboard.New(store.DB)
	announcements := announcement.New(store.DB, *dir)
	mediaSvc := media.New(store.DB, *dir)
	printSvc := print.New(store.DB)
	lmsSvc := lms.New(store.DB, *dir)
	secureCookies := manager.TLSEnabled()
	manager.SetHandler(control.PublicHandler(manager, identities, academics, exams, dashboards, attempts, announcements, web.Handler(), control.PublicConfig{
		SecureCookies: secureCookies,
		Media:         mediaSvc,
		Print:         printSvc,
		LMS:           lmsSvc,
	}))
	if *host != "" || *appPort != 0 {
		c := manager.State().Config
		if *host != "" {
			c.Host = *host
		}
		if *appPort != 0 {
			c.Port = *appPort
		}
		if err := manager.Configure(c); err != nil {
			return err
		}
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return fmt.Errorf("Control Center: %w", err)
	}
	defer listener.Close()
	token, err := control.NewToken()
	if err != nil {
		return err
	}
	cookieToken, err := control.NewToken()
	if err != nil {
		return err
	}
	server := &control.Server{Manager: manager, Token: token, CookieToken: cookieToken, Host: listener.Addr().String(), DataDir: *dir, Version: version, Assets: web.Handler(), Identity: identities, Academic: academics, Exams: exams, Media: mediaSvc, Print: printSvc, SecureCookies: secureCookies}
	url := "http://" + listener.Addr().String()
	contents, _ := json.Marshal(runtimeFile{url, token})
	infoPath := filepath.Join(*dir, "control.json")
	if err := os.WriteFile(infoPath, contents, 0600); err != nil {
		return err
	}
	if err := os.Chmod(infoPath, 0600); err != nil {
		return err
	}
	defer os.Remove(infoPath)
	if command == "serve" {
		if err := manager.Start(); err != nil {
			return err
		}
	}
	defer manager.Stop()
	log.Add("INFO", "Control Center siap. Database lokal berhasil dibuka.")
	fmt.Printf("\nOCBT Community %s\nControl Center: %s/#token=%s\nData: %s\n\n", version, url, token, *dir)
	srv := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.Serve(listener) }()
	if command == "dashboard" && !*noBrowser {
		if err := openBrowser(url + "/#token=" + token); err != nil {
			log.Add("WARN", "Browser tidak tersedia; buka tautan Control Center dari terminal.")
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), shutdownSignals()...)
	defer cancel()
	select {
	case <-ctx.Done():
	case err := <-serverErr:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
	}
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(shutdown)
}

func client(command, dir string) error {
	data, err := os.ReadFile(filepath.Join(dir, "control.json"))
	if err != nil {
		return fmt.Errorf("instance belum aktif: %w", err)
	}
	var info runtimeFile
	if err := json.Unmarshal(data, &info); err != nil {
		return err
	}
	method, path := "GET", "/api/status"
	if command != "status" {
		method = "POST"
		path = "/api/server/" + command
	}
	req, err := http.NewRequest(method, info.URL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+info.Token)
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode != 200 {
		return fmt.Errorf("%s", body)
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, body, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(body))
	}
	return nil
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return fmt.Errorf("tidak ada desktop")
		}
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
