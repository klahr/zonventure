// Command server is the zv adventure backend.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"github.com/klahr/zonventure/internal/settings"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/klahr/zonventure/internal/adventure"
	"github.com/klahr/zonventure/internal/auth"
	"github.com/klahr/zonventure/internal/components"
	"github.com/klahr/zonventure/internal/db"
	"github.com/klahr/zonventure/internal/effects"
	"github.com/klahr/zonventure/internal/logx"
	"github.com/klahr/zonventure/internal/mailer"
	"github.com/klahr/zonventure/internal/metrics"
	"github.com/klahr/zonventure/internal/payments"
	"github.com/klahr/zonventure/internal/retention"
	"github.com/klahr/zonventure/internal/scheduler"
	"github.com/klahr/zonventure/internal/server"
	"github.com/klahr/zonventure/internal/updates"
	"github.com/klahr/zonventure/internal/webhooks"
	"github.com/klahr/zonventure/internal/ws"
)

// version is the build identifier surfaced on /api/version. Default
// "dev"; production builds override it via
//
//	go build -ldflags="-X main.version=$(git describe --always --dirty)"
//
// The accompanying commit / build time / dirty flag come from
// runtime/debug.ReadBuildInfo and don't need ldflags.
var version = "dev"

// envIntDefault returns the integer value of the named env var, or the
// fallback when the var is unset or unparseable. Lets us share env-vs-flag
// configuration logic for retention thresholds the same way ZV_PUBLIC_URL
// already does.
func envIntDefault(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

// changelogURL reads ZV_CHANGELOG_URL: unset uses the upstream default,
// set but empty turns update checks off.
func changelogURL() string {
	v, set := os.LookupEnv("ZV_CHANGELOG_URL")
	if set && strings.TrimSpace(v) == "" {
		return updates.Off
	}
	return strings.TrimSpace(v)
}

// oidcRedirectMismatch reports whether the SSO redirect URL is not
// the public URL's /auth/oidc/callback, where the callback is served.
// Without a public URL only the path is checked.
func oidcRedirectMismatch(redirect, public string) bool {
	r, err := url.Parse(strings.TrimSpace(redirect))
	if err != nil || strings.TrimRight(r.Path, "/") != "/auth/oidc/callback" {
		return true
	}
	if strings.TrimSpace(public) == "" {
		return false
	}
	p, err := url.Parse(strings.TrimSpace(public))
	return err != nil || !strings.EqualFold(r.Scheme, p.Scheme) || !strings.EqualFold(r.Host, p.Host)
}

// totpKeyOpensStored reports whether key decrypts a stored two-factor
// secret; true when none is stored or the database can't be asked.
func totpKeyOpensStored(d *sql.DB, key []byte) bool {
	var blob []byte
	err := d.QueryRow(`SELECT totp_secret_encrypted FROM users WHERE totp_secret_encrypted IS NOT NULL LIMIT 1`).Scan(&blob)
	if err != nil {
		return true
	}
	_, err = auth.OpenSecret(key, blob)
	return err == nil
}

// plainHTTPPublicURL reports whether u is an http:// origin on a host
// other than localhost or a loopback address (legitimate for dev).
func plainHTTPPublicURL(u string) bool {
	p, err := url.Parse(strings.TrimSpace(u))
	if err != nil || !strings.EqualFold(p.Scheme, "http") {
		return false
	}
	h := p.Hostname()
	if strings.EqualFold(h, "localhost") {
		return false
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return false
	}
	return true
}

// envTruthy reads a boolean-flavoured env var. Anything in the standard
// "yes/true/on" set (case-insensitive, trimmed) flips it on; everything
// else — empty, "0", "false", garbage — stays off. Matches the
// docker-compose / systemd convention where ZV_FLAG=1 is the obvious
// way to switch a behaviour on.
func envTruthy(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func main() {
	var (
		addr              = flag.String("addr", ":8080", "listen address")
		dsn               = flag.String("dsn", "", "postgres DSN (libpq URL or key=val); falls back to $DATABASE_URL")
		secureCookie      = flag.Bool("secure-cookie", false, "force Secure flag on cookies even when the request looks plain HTTP; auto-detects from r.TLS / X-Forwarded-Proto otherwise")
		publicURL         = flag.String("public-url", os.Getenv("ZV_PUBLIC_URL"), "externally-reachable origin (e.g. https://zv.example) used to build links in outbound emails")
		sessionTTL        = flag.Duration("session-ttl", auth.SessionTTL, "how long a staff login stays valid (e.g. 24h, 168h, 720h); newly-set sessions only")
		logLevel          = flag.String("log-level", "INFO", "initial log level (DEBUG|INFO|WARN|ERROR)")
		seedAdmin         = flag.String("seed-admin", "", "if set, create/update a global admin as username:password")
		seedArranger      = flag.String("seed-arranger", "", "if set, create/update an org_admin arranger as username:password in the default Arrangers org")
		seedPublisher     = flag.String("seed-publisher", "", "if set, create/update an org_admin as username:password in the catalog publisher org")
		seedDemoAdvFlag   = flag.Bool("seed-demo-adventure", false, "install the demo adventure (puzzles + placeholder images)")
		seedDemoFlag      = flag.Bool("seed-demo", false, "install a full demo dataset and exit")
		revokeFlag        = flag.String("revoke-sessions", "", `if set, drop staff sessions and exit. Pass a username to scope, or "all" to nuke every session+slot session`)
		backupFlag        = flag.Bool("backup", false, "stream a pg_dump of the configured database to stdout and exit; redirect to a file (e.g. `zv -backup > zv.sql`)")
		restoreFlag       = flag.Bool("restore", false, "read a pg_dump from stdin and replay it into the configured database; pair with -backup for round-trips")
		exportOrgFlag     = flag.Int64("export-org", 0, "stream a self-host → hosted migration bundle for the given org id to stdout and exit (e.g. `zv -export-org=1 > bundle.zip`)")
		importOrgFlag     = flag.Bool("import-org", false, "read an org migration bundle from stdin and replay it into the configured database as a fresh org")
		retentionInterval = flag.Duration("retention-interval", time.Hour, "how often the retention sweeper runs")
		dbMaxOpenConns    = flag.Int("db-max-open-conns", envIntDefault("ZV_DB_MAX_OPEN_CONNS", 0), "Postgres pool: max open connections (0 = default 25). Bound by the cluster's max_connections")
		dbMaxIdleConns    = flag.Int("db-max-idle-conns", envIntDefault("ZV_DB_MAX_IDLE_CONNS", 0), "Postgres pool: max idle connections kept warm (0 = default 5)")
	)
	flag.Parse()
	logx.SetLevel(logx.ParseLevel(*logLevel))
	auth.SetSessionTTL(*sessionTTL)

	connStr := *dsn
	if connStr == "" {
		connStr = os.Getenv("DATABASE_URL")
	}
	if connStr == "" {
		log.Fatalf("no postgres DSN: pass -dsn or set DATABASE_URL")
	}

	// Backup / restore run before db.Open so the app's connection pool
	// and migration logic don't fight with the dump or replay. Both are
	// terminal — the process exits as soon as the operation finishes.
	if runOneShot(connStr, oneShotFlags{
		backup:    *backupFlag,
		restore:   *restoreFlag,
		exportOrg: *exportOrgFlag,
		importOrg: *importOrgFlag,
	}) {
		return
	}

	sqlDB, err := db.OpenWithOpts(connStr, db.Opts{
		MaxOpenConns: *dbMaxOpenConns,
		MaxIdleConns: *dbMaxIdleConns,
	})
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer sqlDB.Close()

	// Seeds run in a fixed order (admin → arranger → adventure → full demo)
	// so `make seed` can combine flags in one invocation. If any seed
	// flag is set the server exits without starting the listener.
	if runSeeds(sqlDB, seedFlags{
		admin:         *seedAdmin,
		arranger:      *seedArranger,
		publisher:     *seedPublisher,
		demoAdventure: *seedDemoAdvFlag,
		demo:          *seedDemoFlag,
		revoke:        *revokeFlag,
	}) {
		return
	}

	// Optional first-run admin seed driven by an env var. Lets the
	// canonical Docker setup boot a usable system from `docker compose
	// up -d` without a follow-up `-seed-admin` command. Idempotent: if
	// any global admin already exists this is a no-op, so the env var
	// is safe to leave in compose.yaml across restarts.
	if v := os.Getenv("ZV_SEED_ADMIN"); v != "" {
		if err := seedAdminIfMissing(sqlDB, v); err != nil {
			log.Fatalf("seed admin (env): %v", err)
		}
	}

	lib := adventure.New(sqlDB)
	logx.Info("adventure.library.loaded", "count", len(lib.List()))

	hub := ws.NewHub()
	mail, err := mailer.FromEnv()
	if err != nil {
		log.Fatalf("mailer config: %v", err)
	}
	if _, isLog := mail.(mailer.LogMailer); isLog && strings.HasPrefix(os.Getenv("ZV_PUBLIC_URL"), "https://") {
		logx.Warn("mailer.not_configured", "msg", "ZV_SMTP_HOST is unset: verification, reset and invite mail is only logged, never sent")
	}
	if plainHTTPPublicURL(os.Getenv("ZV_PUBLIC_URL")) {
		logx.Warn("public_url.plain_http", "msg", "ZV_PUBLIC_URL is plain http on a non-local host: links in mail and session cookies travel unencrypted; use https")
	}
	if err := settings.LoadCurrency(); err != nil {
		log.Fatalf("ZV_CURRENCY: %v", err)
	}
	if err := settings.LoadLocale(); err != nil {
		log.Fatal(err)
	}
	mapCenter := strings.TrimSpace(os.Getenv("ZV_MAP_CENTER"))
	if mapCenter != "" && !server.ValidMapCenter(mapCenter) {
		log.Fatalf("ZV_MAP_CENTER: %q is not \"lat,lng\"", mapCenter)
	}
	// Optional ZV_TOTP_KEY: the AES-256-GCM key wrapping
	// users.totp_secret_encrypted. When set we surface MFA in the
	// components panel and accept TOTP enrolments; when missing the
	// enrol endpoints decline cleanly and the login flow stays
	// password-only. Lose-the-key recovery: every enrolled user has
	// to re-enrol, so back the value up alongside DB credentials.
	var totpKey []byte
	if k, kerr := auth.LoadTOTPKey(); kerr == nil {
		totpKey = k
	} else if !errors.Is(kerr, auth.ErrTOTPKeyMissing) {
		log.Fatalf("ZV_TOTP_KEY: %v", kerr)
	}
	if totpKey != nil && !totpKeyOpensStored(sqlDB, totpKey) {
		logx.Warn("auth.totp_key.mismatch", "msg", "ZV_TOTP_KEY does not decrypt the stored two-factor secrets: users who set up 2FA can't sign in; restore the key they were enrolled with")
	}
	oidcClient := loadOIDC(*publicURL)
	if err := payments.ValidateProvider(os.Getenv("ZV_PAYMENTS_PROVIDER"), settings.IsDevEnv(),
		os.Getenv("ZV_STRIPE_SECRET_KEY"), os.Getenv("ZV_STRIPE_WEBHOOK_SECRET")); err != nil {
		logx.Error("payments.config", "err", err.Error())
		os.Exit(1)
	}
	// Pay the one-shot decoy-hash construction cost before traffic
	// lands so the very first /api/auth/login on an unknown user
	// already finds the sentinel ready. Otherwise that request pays
	// hashSecret + verify (~100ms) while subsequent ones pay only
	// verify (~50ms), re-opening the user-enumeration timing oracle
	// VerifyPassword's user-not-found branch is meant to close.
	auth.PrimeDecoyHash()
	// ZV_TRUSTED_PROXIES is a comma-separated CIDR/IP list naming the
	// reverse proxies whose X-Forwarded-* headers we honour. Empty
	// (the default) means "trust nothing" — auth.ClientIP and the
	// trustedProxyRealIP middleware ignore forwarded headers, which
	// is the correct posture for a directly-reachable self-host. An
	// operator behind nginx/Caddy/Cloudflare-Tunnel sets this to
	// their internal subnet (e.g. "127.0.0.1,::1" for sidecar mode,
	// "10.0.0.0/8" for a private VPC).
	if spec := os.Getenv("ZV_TRUSTED_PROXIES"); spec != "" {
		prefixes, err := auth.ParseTrustedProxies(spec)
		if err != nil {
			log.Fatalf("ZV_TRUSTED_PROXIES: %v", err)
		}
		auth.SetTrustedProxies(prefixes)
		logx.Info("auth.trusted_proxies", "count", len(prefixes))
	}
	h := server.New(server.Config{
		DB:           sqlDB,
		Library:      lib,
		Hub:          hub,
		SecureCookie: *secureCookie,
		Mailer:       mail,
		PublicURL:    *publicURL,
		HomeOrg:      strings.TrimSpace(os.Getenv("ZV_HOME_ORG")),
		ShopHost:     strings.ToLower(strings.TrimSpace(os.Getenv("ZV_SHOP_HOST"))),
		Components:   describeComponents(mail, os.Getenv("ZV_STRIPE_SECRET_KEY"), os.Getenv("ZV_STRIPE_WEBHOOK_SECRET"), os.Getenv("ZV_METRICS_ADDR"), os.Getenv("ZV_PAYMENTS_PROVIDER"), totpKey != nil),
		TOTPKey:      totpKey,
		// Everything else on the legal pages is set under Settings → Legal.
		Legal: server.LegalConfig{
			MapTileURL:         os.Getenv("ZV_MAP_TILE_URL"),
			MapTileAttribution: os.Getenv("ZV_MAP_TILE_ATTRIBUTION"),
			MapStyleURL:        os.Getenv("ZV_MAP_STYLE_URL"),
			MapProvider:        os.Getenv("ZV_MAP_PROVIDER"),
			MapCenter:          mapCenter,
		},
		StripeSecretKey:            os.Getenv("ZV_STRIPE_SECRET_KEY"),
		StripeWebhookSecret:        os.Getenv("ZV_STRIPE_WEBHOOK_SECRET"),
		StripeConnectWebhookSecret: os.Getenv("ZV_STRIPE_CONNECT_WEBHOOK_SECRET"),
		// PaymentsProvider lets the operator override which
		// payments.Provider impl gets wired. Empty = auto (stripe
		// when keys present, else nil); "simulated" picks the
		// dev-only no-money impl that auto-confirms checkouts in-
		// process. Useful for CI / local dev where you want to
		// walk a buy flow without real Stripe credentials.
		PaymentsProvider: os.Getenv("ZV_PAYMENTS_PROVIDER"),
		Env:              os.Getenv("ZV_ENV"),
		Version:          version,
		WebOverrideDir:   os.Getenv("ZV_WEB_OVERRIDE_DIR"),
		ChangelogURL:     changelogURL(),
		OIDC:             oidcClient,
	})

	srv := &http.Server{
		Addr:    *addr,
		Handler: h,
		// Read/write/idle timeouts cap how long the server holds a
		// connection in any one state, so a misbehaving client (slow
		// loris-style attack, hung upload, idle-and-forgotten socket)
		// can't sit on a goroutine indefinitely.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		// 1 MB header cap — well above what any sane client sends,
		// and rejects oversized/malformed headers at the front door.
		MaxHeaderBytes: 1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Optional metrics listener. Off by default — self-hosters who don't
	// configure it never expose /metrics, so a misconfigured reverse
	// proxy can't accidentally surface ops data. Bind to 127.0.0.1
	// in production unless you front it with auth.
	if mAddr := os.Getenv("ZV_METRICS_ADDR"); mAddr != "" {
		go metrics.ServeAddr(ctx, mAddr)
	}

	// Sweep for scheduled events every second and auto-start any that
	// are due. A 1s tick is what makes the player + live-view countdowns
	// transition from "scheduled" to "running" within a second of
	// hitting zero — a 15s sweep made the digits sit at "Go!" / 00:00
	// for an awkward up-to-15-second pause. The query is "SELECT … WHERE
	// state = 'scheduled' AND scheduled_at <= now()" against an indexed
	// column, so 60 queries/min on an idle system is trivial DB load.
	schedDone := scheduler.Start(ctx, sqlDB, hub, time.Second)

	// Privacy-retention sweeper: prunes location pings + answer attempts
	// from completed runs and ages out auth_events. The periods are set
	// under Settings → Legal and read on every sweep; 0 disables.
	retDone := retention.Start(ctx, sqlDB, retention.Config{
		Days: func() (int, int, int, int) {
			l := settings.CurrentLegal()
			return l.LocationRetentionDays, l.AuditRetentionDays, l.PartyRetentionDays, l.AddressRetentionDays
		},
		Interval: *retentionInterval,
	})

	// Outbound webhook delivery worker. Drains webhook_deliveries
	// rows enqueued by the various Publish call sites and POSTs them
	// to customer endpoints with HMAC signatures + exponential
	// backoff retry.
	webhookDone := webhooks.Start(ctx, sqlDB)

	// Graph "Call a webhook" and "Send an email" steps, queued with
	// the team's move in graph_effect_outbox and sent from here.
	effectsDone := effects.Start(ctx, sqlDB, mail, *publicURL)

	go func() {
		logx.Info("http.listening", "addr", *addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	logx.Info("http.shutdown")
	// Notify live WebSocket clients before tearing the listener down.
	// srv.Shutdown only drains in-flight HTTP — hijacked WS upgrades
	// are invisible to it, so without this announce the client just
	// sees the TCP connection drop on process exit. The hub fans the
	// frame out to every topic on a best-effort basis (drop-oldest
	// backpressure if a subscriber is slow); we sleep briefly so the
	// per-connection write goroutine has time to flush before the
	// listener stops accepting.
	hub.PublishAll("server_closing", map[string]string{
		"reason": "shutdown",
	})
	time.Sleep(250 * time.Millisecond)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logx.Error("http.shutdown.failed", "err", err)
	}
	// Wait for the scheduler tick goroutine to fully exit before
	// returning, so an in-flight sweep finishes its UPDATE rather than
	// being cut mid-statement when the process dies. Bounded by the
	// signal context plus a small grace window: if the scheduler is
	// somehow stuck we still exit instead of hanging the operator.
	select {
	case <-schedDone:
	case <-time.After(5 * time.Second):
		logx.Warn("scheduler.shutdown.timeout")
	}
	select {
	case <-retDone:
	case <-time.After(5 * time.Second):
		logx.Warn("retention.shutdown.timeout")
	}
	// Webhooks worker: a 5s grace beyond the scheduler since an
	// in-flight POST can take up to the http.Client.Timeout (30s).
	// Worst case: we drop in-flight deliveries; they remain in
	// status='pending' and the next process restart picks them up.
	select {
	case <-webhookDone:
	case <-time.After(35 * time.Second):
		logx.Warn("webhooks.shutdown.timeout")
	}
	// Stopped by the same cancel, so this rarely waits: a call cut off
	// mid-flight keeps its lease and is sent again after it lapses.
	select {
	case <-effectsDone:
	case <-time.After(35 * time.Second):
		logx.Warn("effects.shutdown.timeout")
	}
}

// oneShotFlags are the terminal database operations that run instead
// of the server.
type oneShotFlags struct {
	backup, restore, importOrg bool
	exportOrg                  int64
}

// runOneShot runs the first requested one-shot operation against
// connStr, exiting fatally on failure. It reports whether one ran, in
// which case the caller should exit without starting the server.
func runOneShot(connStr string, f oneShotFlags) bool {
	ops := []struct {
		on  bool
		run func() error
	}{
		{f.backup, func() error { return runBackup(connStr, os.Stdout) }},
		{f.restore, func() error { return runRestore(connStr, os.Stdin) }},
		{f.exportOrg > 0, func() error { return runExportOrg(connStr, f.exportOrg, os.Stdout) }},
		{f.importOrg, func() error { return runImportOrg(connStr, os.Stdin) }},
	}
	for _, op := range ops {
		if op.on {
			if err := op.run(); err != nil {
				log.Fatalf("%v", err)
			}
			return true
		}
	}
	return false
}

// seedFlags are the seed and session-revoke flags; each runs instead
// of the server.
type seedFlags struct {
	admin, arranger, publisher string
	demoAdventure, demo        bool
	revoke                     string
}

// runSeeds runs every requested seed in a fixed order (admin →
// arranger → publisher → adventure → full demo → revoke), exiting
// fatally on the first failure. It reports whether any ran, in which
// case the caller should exit without starting the server.
func runSeeds(d *sql.DB, f seedFlags) bool {
	steps := []struct {
		on   bool
		name string
		run  func() (string, error)
	}{
		{f.admin != "", "seed admin", func() (string, error) {
			return "admin user ready", seedAdminUser(d, f.admin)
		}},
		{f.arranger != "", "seed arranger", func() (string, error) {
			return "arranger ready in org Arrangers", seedArrangerUser(d, f.arranger)
		}},
		{f.publisher != "", "seed publisher", func() (string, error) {
			return "publisher ready in the catalog publisher org", seedPublisherUser(d, f.publisher)
		}},
		{f.demoAdventure, "seed demo adventure", func() (string, error) {
			return "demo adventure ready", seedDemoAdventure(d)
		}},
		{f.demo, "seed demo", func() (string, error) {
			return `demo data installed. Log in at /arrange as admin/admin, boss/s3cret (org_admin) or jane/jane (org_member). Players use per-slot magic links — copy them from Events → Event #1 → Edit team.`,
				seedDemo(context.Background(), d)
		}},
		{f.revoke != "", "revoke sessions", func() (string, error) {
			n, err := revokeSessions(d, f.revoke)
			return fmt.Sprintf("revoked %d session row(s) for target %q", n, f.revoke), err
		}},
	}
	ran := false
	for _, s := range steps {
		if !s.on {
			continue
		}
		msg, err := s.run()
		if err != nil {
			log.Fatalf("%s: %v", s.name, err)
		}
		log.Print(msg)
		ran = true
	}
	return ran
}

// loadOIDC builds the SSO client from ZV_OIDC_*. When ZV_OIDC_ENABLED=1
// it attempts OpenID Connect discovery against the configured issuer.
// A config error exits the process so a misconfigured env file fails
// loudly; a failed discovery only hides SSO until a background retry
// succeeds. Disabled (the default) leaves SSO endpoints 404'd and the
// login UI hides the SSO button. publicURL is used to check the
// redirect URL.
func loadOIDC(publicURL string) *auth.OIDC {
	cfg := auth.OIDCConfig{
		Enabled:      envTruthy("ZV_OIDC_ENABLED"),
		Issuer:       os.Getenv("ZV_OIDC_ISSUER"),
		ClientID:     os.Getenv("ZV_OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("ZV_OIDC_CLIENT_SECRET"),
		HostedDomain: os.Getenv("ZV_OIDC_HOSTED_DOMAIN"),
		RedirectURL:  os.Getenv("ZV_OIDC_REDIRECT_URL"),
		OrgName:      os.Getenv("ZV_OIDC_ORG_NAME"),
		Open:         envTruthy("ZV_OIDC_OPEN"),
		ButtonLabel:  os.Getenv("ZV_OIDC_BUTTON_LABEL"),
		ProviderName: os.Getenv("ZV_OIDC_PROVIDER_NAME"),
	}
	client, err := auth.NewOIDC(context.Background(), cfg)
	if err != nil {
		// logx rather than log.Fatalf, so the line honours ZV_LOG_FORMAT.
		logx.Error("auth.oidc.config", "err", err.Error())
		os.Exit(1)
	}
	if client.Enabled() {
		logx.Info("auth.oidc.ready", "issuer", cfg.Issuer, "hosted_domain", cfg.HostedDomain)
	}
	if client.Configured() && !cfg.Open && strings.TrimSpace(cfg.HostedDomain) == "" {
		logx.Warn("auth.oidc.no_hosted_domain", "msg", "ZV_OIDC_HOSTED_DOMAIN is empty: anyone the issuer signs in gets an account; use a tenant-scoped issuer or set it")
	}
	if client.Configured() && oidcRedirectMismatch(cfg.RedirectURL, publicURL) {
		logx.Warn("auth.oidc.redirect_url", "redirect_url", cfg.RedirectURL, "public_url", publicURL,
			"msg", "ZV_OIDC_REDIRECT_URL should be ZV_PUBLIC_URL followed by /auth/oidc/callback: the identity provider sends users back to it, so sign-in fails there")
	}
	if !client.Configured() && (cfg.Issuer != "" || cfg.ClientID != "") {
		logx.Warn("auth.oidc.disabled", "msg", "ZV_OIDC_* settings are present but ZV_OIDC_ENABLED is not set to 1: SSO stays off")
	}
	return client
}

// describeComponents builds the snapshot of pluggable seams the
// admin "Installed components" panel renders. The values come from
// the same configuration mailer.FromEnv etc. read, so the panel
// reflects what actually got wired — not what the operator might
// have intended to wire. Add an entry whenever a new seam is
// introduced (e.g. a payments interface, a blob-storage interface);
// keep entries pure descriptive — no side effects, no DB calls.
func describeComponents(m mailer.Mailer, stripeKey, stripeWebhookSecret, metricsAddr, paymentsOverride string, totpEnabled bool) []components.Component {
	mailerImpl, mailerEnabled, mailerNotes := "log", false, "mail is written to the server log, not sent; set $ZV_SMTP_HOST to send real mail"
	if _, ok := m.(*mailer.SMTPMailer); ok {
		mailerImpl, mailerEnabled, mailerNotes = "smtp", true, ""
	}
	// Payments component: the runtime decision tree mirrors what
	// server.New does — explicit ZV_PAYMENTS_PROVIDER wins, else
	// auto-discover stripe when both creds are present, else fall
	// back to the in-app simulated/free/invoice flow.
	stripeOK := stripeKey != "" && stripeWebhookSecret != ""
	paymentsImpl, paymentsEnabled, paymentsNotes := "none", false, "no payment provider: free and invoice flows only; set $ZV_STRIPE_SECRET_KEY and $ZV_STRIPE_WEBHOOK_SECRET to enable Stripe"
	switch strings.ToLower(strings.TrimSpace(paymentsOverride)) {
	case "simulated":
		paymentsImpl, paymentsEnabled, paymentsNotes = "simulated", true, "DEV ONLY — auto-confirms checkouts in-process; no money moves"
	case "stripe", "":
		if stripeOK {
			paymentsImpl, paymentsEnabled, paymentsNotes = "stripe", true, ""
		} else if stripeKey != "" {
			paymentsNotes = "Stripe: secret key set, $ZV_STRIPE_WEBHOOK_SECRET missing — paid checkout is unavailable"
		} else if stripeWebhookSecret != "" {
			paymentsNotes = "Stripe: webhook secret set, $ZV_STRIPE_SECRET_KEY missing — paid checkout is unavailable"
		}
	}
	metricsEnabled := metricsAddr != ""
	metricsNotes := "set $ZV_METRICS_ADDR to expose /metrics"
	if metricsEnabled {
		metricsNotes = "exposed at " + metricsAddr
	}
	return []components.Component{
		{Name: "mailer", Impl: mailerImpl, Enabled: mailerEnabled, Notes: mailerNotes},
		{Name: "payments", Impl: paymentsImpl, Enabled: paymentsEnabled, Notes: paymentsNotes},
		{Name: "metrics", Impl: "prometheus", Enabled: metricsEnabled, Notes: metricsNotes},
		{Name: "storage", Impl: "db-blob", Enabled: true, Notes: "team avatars and page images live in Postgres"},
		{Name: "auth", Impl: "local-password", Enabled: true},
		{Name: "mfa", Impl: "totp", Enabled: totpEnabled, Notes: mfaNotes(totpEnabled)},
		{Name: "webhooks", Impl: "signed-post", Enabled: true},
		{Name: "roster-importers", Impl: "json, csv", Enabled: true},
	}
}

// mfaNotes is the operator-facing hint for the MFA registry row —
// short, with the env-var name when missing so the fix is obvious
// from the Settings page.
func mfaNotes(enabled bool) string {
	if enabled {
		return "RFC 6238 TOTP, opt-in per user"
	}
	return "set $ZV_TOTP_KEY (32 bytes base64) to enable TOTP enrolment"
}

// seedAdminIfMissing is the env-var-friendly twin of seedAdminUser:
// instead of upserting unconditionally, it only creates the admin when
// no global admin exists yet. Lets ZV_SEED_ADMIN sit in a Docker
// compose file forever without ever clobbering a real password an
// operator set after the first login.
func seedAdminIfMissing(d *sql.DB, creds string) error {
	var n int
	if err := d.QueryRow(
		`SELECT count(*) FROM users WHERE is_admin = TRUE`,
	).Scan(&n); err != nil {
		return fmt.Errorf("count admins: %w", err)
	}
	if n > 0 {
		logx.Info("seed-admin.skipped", "reason", "admin exists")
		return nil
	}
	if err := seedAdminUser(d, creds); err != nil {
		return err
	}
	username, _, _ := strings.Cut(creds, ":")
	logx.Info("seed-admin.created", "username", username)
	return nil
}

// seedAdminUser upserts a global-admin user from a "username:password" flag
// value. Used to bootstrap the very first admin on a fresh database.
//
// Stamps password_is_default=1 when the seeded password is one of the
// well-known docs/defaults ("admin", "rootpw"). Login + whoami surface
// the flag to the UI as a loud banner so an operator who skipped the
// "change me immediately" step in docs/selfhosting.md doesn't expose a
// takeover-trivial admin to the public internet.
func seedAdminUser(d *sql.DB, creds string) error {
	i := strings.IndexByte(creds, ':')
	if i <= 0 || i == len(creds)-1 {
		return errors.New(`expected "username:password"`)
	}
	username, password := creds[:i], creds[i+1:]
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	isDefault := 0
	if password == "admin" || password == "rootpw" {
		isDefault = 1
	}
	// The first global admin also reviews store listings, so a fresh
	// install can approve one; later admins opt in under Reviewers.
	_, err = d.Exec(`
		INSERT INTO users(username, password_hash, is_admin, password_is_default, listing_reviewer)
		VALUES ($1, $2, TRUE, $3, NOT EXISTS (SELECT 1 FROM users WHERE is_admin))
		ON CONFLICT(username) DO UPDATE SET
		  password_hash = excluded.password_hash,
		  is_admin = TRUE,
		  password_is_default = excluded.password_is_default
	`, username, hash, isDefault)
	return err
}

// revokeSessions clears server-side session rows so cookie holders are
// forced through the login flow on their next request. target may be a
// username (drops just that user's staff sessions) or the literal "all"
// (drops every staff session AND every slot session — the emergency
// "log everyone out" lever).
//
// Returns the total number of rows deleted across both tables. An
// unknown username yields a non-nil error so the operator notices a
// typo rather than thinking it succeeded silently.
func revokeSessions(d *sql.DB, target string) (int64, error) {
	if target == "all" {
		var total int64
		for _, table := range []string{"sessions", "slot_sessions"} {
			res, err := d.Exec("DELETE FROM " + table)
			if err != nil {
				return total, fmt.Errorf("delete %s: %w", table, err)
			}
			n, _ := res.RowsAffected()
			total += n
		}
		return total, nil
	}
	var userID int64
	if err := d.QueryRow(`SELECT id FROM users WHERE username = $1`, target).Scan(&userID); err != nil {
		return 0, fmt.Errorf("user %q not found: %w", target, err)
	}
	res, err := d.Exec(`DELETE FROM sessions WHERE user_id = $1`, userID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
