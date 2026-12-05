// Command looplite starts the LoopLite platform server.
//
// LoopLite is a task dispatcher. It keeps a requirement pool, a resource
// repository of CLI configurations, skills and MCP server definitions, and a
// work-order state machine. Agents claim work orders, report progress and
// hand back their outputs. The platform itself never runs a CLI and never
// installs one.
//
// The binary is also the CLI exit of the platform (规格五): `looplite login`,
// `looplite tasks ...` and `looplite resources ...` talk to a running server.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"looplite/internal/authsession"
	"looplite/internal/config"
	"looplite/internal/credcrypt"
	"looplite/internal/httpapi"
	"looplite/internal/preview"
	"looplite/internal/repo"
	"looplite/migrations"

	"github.com/gin-gonic/gin"
)

// storageDriver names the datastore the DSN selects. The rule lives in the
// repo layer, so every part of the platform reads a datastore the same way.
func storageDriver(dsn string) string {
	if repo.IsMySQLDSN(dsn) {
		return "mysql"
	}
	return "sqlite"
}

// applyBaselineScripts applies the SQL scripts under migrations/ and exits.
// This is the assembly flow of the schema: it runs outside the start-up path
// of the service, so the service never migrates the database under itself.
func applyBaselineScripts(dsn string) {
	release, err := waitSQLiteLock(dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer release()
	store, err := repo.Connect(dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	applied, err := migrations.Apply(store.DB)
	if err != nil {
		log.Fatal(err)
	}
	if len(applied) == 0 {
		log.Printf("migrations: nothing to apply")
		return
	}
	log.Printf("migrations: applied %v", applied)
}

func main() {
	// The client subcommands of 规格五 dispatch before any server flag is
	// read: `looplite login|tasks|resources ...` talks to a running platform,
	// everything else starts one.
	if len(os.Args) > 1 && cliCommand(os.Args[1]) {
		os.Exit(runCLI(os.Args[1:]))
	}
	addr := flag.String("addr", "", "HTTP listen address; overrides LOOPLITE_HTTP_PORT")
	dsn := flag.String("db", "", "datastore DSN: a MySQL DSN opens MySQL, anything else is a SQLite file")
	tlsCert := flag.String("tls-cert", "", "optional TLS certificate path")
	tlsKey := flag.String("tls-key", "", "optional TLS private key path")
	applyMigrations := flag.Bool("migrate", false, "apply the SQL scripts under migrations/ and exit")
	flag.Parse()
	loadDotEnv()

	resolved := resolveDSN(*dsn)
	if resolved == "" {
		log.Fatal("no datastore configured: set -db or LOOPLITE_DB_DSN")
	}
	if *applyMigrations {
		applyBaselineScripts(resolved)
		return
	}
	releaseLock, err := holdSQLiteLock(resolved)
	if err != nil {
		log.Fatal(err)
	}
	defer releaseLock()
	store, err := repo.Open(resolved)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	keyring, err := credcrypt.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	store.SetCredentialKeyring(keyring)
	if keyring == nil {
		log.Printf("%s is not set: stored secrets stay readable, storing a new one returns credential_key_missing",
			credcrypt.EnvKeys)
	} else {
		log.Printf("credential keyring current_kid=%s", keyring.CurrentKID())
	}

	listenAddr, err := config.ListenAddr(strings.TrimSpace(*addr))
	if err != nil {
		log.Fatal(err)
	}

	previewCfg := preview.LoadConfig()
	previews := preview.NewService(store, preview.NewDBStore(store), previewCfg)

	if authsession.SessionSecretIsPinned() {
		log.Printf("session secret: pinned; browser sessions survive a restart")
	} else {
		log.Printf("session secret: ephemeral; browser sessions end at restart (set LOOPLITE_SESSION_SECRET to keep them)")
	}

	gin.SetMode(gin.ReleaseMode)
	router := httpapi.New(store, previews)

	stopScheduler := startScheduler(store)
	defer stopScheduler()

	listener, inherited, err := listenMain(listenAddr)
	if err != nil {
		log.Fatal(err)
	}
	if inherited {
		log.Printf("inherited listener %s from pid %d", listener.Addr(), os.Getppid())
	}
	log.Printf("storage driver=%s", storageDriver(resolved))

	server := &http.Server{Handler: router, ReadHeaderTimeout: 10 * time.Second}
	var handedOver atomic.Bool
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		waitForShutdown(server, listener, &handedOver)
	}()

	displayAddr := listener.Addr().String()
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "localhost" + displayAddr
	}
	serve := func() error { return server.Serve(listener) }
	if *tlsCert != "" && *tlsKey != "" {
		log.Printf("LoopLite listening on https://%s", displayAddr)
		serve = func() error { return server.ServeTLS(listener, *tlsCert, *tlsKey) }
	} else {
		log.Printf("LoopLite listening on http://%s", displayAddr)
	}
	signalReady(handoverStatus)
	if err := serve(); err != nil && err != http.ErrServerClosed && !handedOver.Load() {
		log.Fatal(err)
	}
	<-stopped
}

// waitForShutdown handles the signals the platform reacts to. SIGHUP hands
// the listener to a freshly started binary so a deploy does not drop
// requests; SIGINT and SIGTERM stop the process.
func waitForShutdown(server *http.Server, listener net.Listener, handedOver *atomic.Bool) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	for received := range signals {
		if received == syscall.SIGHUP {
			successor, err := handover(listener, handoverReadyTimeout)
			if err != nil {
				log.Printf("handover failed, this process keeps serving: %v", err)
				continue
			}
			handedOver.Store(true)
			server.SetKeepAlivesEnabled(false)
			_ = listener.Close()
			log.Printf("handover complete: pid %d serves new requests", successor.Pid)
			break
		}
		log.Printf("shutting down on %s", received)
		break
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), resolveDrainTimeout())
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
}

// resolveDSN picks the datastore: the flag wins, then LOOPLITE_DB_DSN, then
// the MySQL DSN of an existing deployment.
func resolveDSN(flagValue string) string {
	for _, candidate := range []string{
		flagValue,
		os.Getenv("LOOPLITE_DB_DSN"),
		os.Getenv("LOOPLITE_MYSQL_DSN"),
	} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// resolveDrainTimeout bounds how long a stopping process waits for in-flight
// requests before it closes the listener.
func resolveDrainTimeout() time.Duration {
	const fallback = 120 * time.Minute
	raw := strings.TrimSpace(os.Getenv("LOOPLITE_DRAIN_TIMEOUT"))
	if raw == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

// loadDotEnv reads KEY=VALUE pairs from the first .env file it finds: the
// working directory and up to three parents, then next to the executable.
// Values already in the environment win and are never overwritten.
func loadDotEnv() {
	var candidates []string
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for i := 0; i < 4; i++ {
			candidates = append(candidates, filepath.Join(dir, ".env"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), ".env"))
	}
	for _, candidate := range candidates {
		raw, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = strings.Trim(strings.TrimSpace(value), `"'`)
			if key != "" && os.Getenv(key) == "" {
				os.Setenv(key, value)
			}
		}
		return
	}
}
