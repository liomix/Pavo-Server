// Package server wires the application: configuration, storage, adapters and
// the HTTP server. The binary in cmd/server only hands it the build metadata and
// turns the returned status into an exit code.
package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/liomix/pavo-server/database"
	"github.com/liomix/pavo-server/internal/admin"
	"github.com/liomix/pavo-server/internal/comment"
	"github.com/liomix/pavo-server/internal/count"
	"github.com/liomix/pavo-server/internal/like"
	"github.com/liomix/pavo-server/internal/location"
	"github.com/liomix/pavo-server/internal/platform/amap"
	"github.com/liomix/pavo-server/internal/platform/audit"
	"github.com/liomix/pavo-server/internal/platform/config"
	"github.com/liomix/pavo-server/internal/platform/httpkit"
	"github.com/liomix/pavo-server/internal/platform/idempotency"
	"github.com/liomix/pavo-server/internal/platform/mail"
	"github.com/liomix/pavo-server/internal/platform/postgres"
)

// idempotencyRetention is how long a recorded key stays replayable. It has to
// outlive the longest retry window a client could plausibly have; a day covers
// any sane one.
const idempotencyRetention = 24 * time.Hour

// startupTimeout bounds connecting to the database and applying migrations.
// A database that is not answering should fail the process quickly and let the
// supervisor retry, not leave a half-started server listening.
const startupTimeout = 15 * time.Second

// Build metadata, injected by `mise run build` through -ldflags.
var (
	version   = "dev"
	commit    = "none"
	buildTime = "unknown"
)

// Main runs the server or an operator subcommand and returns the process exit
// code. Build metadata is passed in rather than read from package state: the
// linker injects it into main, which is where `-X main.version` still points.
func Main(v, c, b string) int {
	version, commit, buildTime = v, c, b

	// `server admin …` is an operator command, not a second server mode: it
	// opens the database, applies migrations and exits. Keeping it in the same
	// binary means there is no separate tool to install or version alongside
	// the server.
	if len(os.Args) > 1 && os.Args[1] == "admin" {
		if err := runAdmin(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "admin:", err)
			return 1
		}
		return 0
	}

	if err := run(); err != nil {
		slog.Error("server exited with error", slog.Any("error", err))
		return 1
	}
	return 0
}

// run builds the object graph and then serves until a signal arrives. It reads
// as the four phases the process actually has: open storage, build the modules,
// build the optional ones, serve.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg.Env)
	slog.SetDefault(logger)

	application := &app{cfg: cfg, logger: logger}
	if err := application.open(); err != nil {
		return err
	}
	defer application.close()

	if err := application.buildAdmin(); err != nil {
		return err
	}
	if err := application.buildContent(); err != nil {
		return err
	}
	if err := application.buildLocation(); err != nil {
		return err
	}
	return application.serve()
}

// app is the object graph of one process. Fields are filled in dependency order
// by the build phase, which is what keeps every step small: a constructor takes
// what it needs from the fields already filled, and nothing reaches for a
// global.
type app struct {
	cfg    *config.Config
	logger *slog.Logger

	ctx     context.Context
	stopCtx context.CancelFunc

	db          *sql.DB
	idempotency *idempotency.Store
	mail        *mail.Store
	queue       *mail.Queue
	closeQueue  func()
	audit       *audit.Store

	// autoApprove reads the moderation switch from the database. It stays nil
	// until the admin service exists, and nil means "review every comment".
	autoApprove func(context.Context) (bool, error)

	admin    *admin.Service
	comments *comment.Service
	counts   *count.Service
	likes    *like.Service

	location       *location.Service
	locationConfig location.HTTPConfig
}

// open brings storage up: the pool, the schema, the startup prune and the mail
// queue. A wrong DATABASE_URL or a pending migration stops the process here,
// before it can answer a single request with a 500.
func (a *app) open() error {
	a.ctx, a.stopCtx = context.WithTimeout(context.Background(), startupTimeout)

	db, err := openDatabase(a.ctx, a.cfg)
	if err != nil {
		a.stopCtx()
		return err
	}
	a.db = db
	a.logger.Info("database ready", slog.String("dsn", postgres.Redact(a.cfg.Database.URL)))

	a.idempotency = idempotency.NewStore(db)

	// Expired keys are pruned once at startup rather than on a ticker: the
	// table only grows with retries, so a single pass per deploy keeps it
	// bounded without adding a background goroutine to shut down.
	if pruned, err := a.idempotency.Prune(a.ctx, idempotencyRetention); err != nil {
		a.logger.Warn("prune idempotency keys", slog.Any("error", err))
	} else if pruned > 0 {
		a.logger.Info("pruned idempotency keys", slog.Int64("rows", pruned))
	}

	// Outbound mail is configured through the API, so the queue reads the
	// settings row on every attempt. The row is seeded once from the
	// environment, which is how a deployment that already had MAIL_* arrives
	// here without anyone retyping it; the stored row owns it afterwards.
	a.mail = mail.NewStore(db)
	if seeded, err := a.mail.Ensure(a.ctx, mailSeed(a.cfg.Mail)); err != nil {
		a.logger.Warn("seed mail settings", slog.Any("error", err))
	} else if seeded {
		a.logger.Info("imported mail settings from the environment")
	}

	a.queue, a.closeQueue = newMailQueue(a.mail, a.logger)
	return nil
}

// close drains the mail queue, closes the pool and releases the startup timer,
// in that order: a queued notification should still leave after a deploy, and a
// closed pool would fail it first.
func (a *app) close() {
	a.closeQueue()
	if err := a.db.Close(); err != nil {
		a.logger.Error("close database", slog.Any("error", err))
	}
	a.stopCtx()
}

// buildAdmin creates the audit trail and the administrator use cases, then runs
// the three startup jobs that belong to them: pruning expired sessions, the
// optional environment bootstrap and the development seed.
func (a *app) buildAdmin() error {
	// The audit trail is shared: the admin module writes to it and serves it,
	// the comment module records moderation actions through the same store, so
	// one page answers "what did this account do" across both.
	a.audit = audit.NewStore(a.db)

	adminService, err := admin.NewService(admin.NewPostgresRepository(a.db),
		admin.WithLogger(a.logger),
		admin.WithSessionTTL(a.cfg.Admin.SessionTTL),
		admin.WithAuditor(a.audit),
		admin.WithAuditStore(a.audit),
		// The plaintext of an initial password is only kept where the console is
		// a local development tool; production never writes it.
		admin.WithPlaintextInitialPassword(a.cfg.Env == config.EnvDevelopment),
	)
	if err != nil {
		return fmt.Errorf("build admin service: %w", err)
	}
	a.admin = adminService

	// The switch lives in the database, so an operator changes it without a
	// restart. A read failure means "review": losing a pending comment into the
	// queue costs a click, publishing something unwanted costs the site.
	a.autoApprove = func(ctx context.Context) (bool, error) {
		policy, err := adminService.CommentPolicy(ctx)
		if err != nil {
			return false, err
		}
		return policy.AutoApprove, nil
	}

	if pruned, err := adminService.PruneExpiredSessions(a.ctx); err != nil {
		a.logger.Warn("prune admin sessions", slog.Any("error", err))
	} else if pruned > 0 {
		a.logger.Info("pruned admin sessions", slog.Int64("rows", pruned))
	}

	// The first administrator is created from the environment, once. Bootstrap
	// is a no-op as soon as any account exists, which is what makes these
	// variables safe to leave set across a restart — and why they should be
	// removed as soon as the account is confirmed working.
	if a.cfg.Admin.BootstrapUsername != "" {
		created, err := adminService.Bootstrap(a.ctx,
			a.cfg.Admin.BootstrapUsername, "", a.cfg.Admin.BootstrapPassword)
		if err != nil {
			return fmt.Errorf("bootstrap administrator: %w", err)
		}
		if created {
			a.logger.Warn("created the first administrator from ADMIN_BOOTSTRAP_*; remove those variables now")
		} else {
			a.logger.Info("administrator bootstrap skipped, accounts already exist")
		}
	}

	// A development database gets the default administrator so a fresh checkout
	// can sign in without running a command first. It is seeded after the
	// bootstrap path, so an explicitly configured account still wins.
	if a.cfg.Env == config.EnvDevelopment {
		if err := seedDevelopmentAdmin(a.ctx, adminService, a.logger); err != nil {
			return err
		}
	}
	return nil
}

// buildContent creates the three reader-facing modules. The comment service is
// the only one with decisions to wire: who reviews a comment, and who hears
// about it once it is approved.
func (a *app) buildContent() error {
	commentOptions := []comment.Option{
		comment.WithLogger(a.logger),
		comment.WithPageSize(a.cfg.Comment.DefaultPageSize, a.cfg.Comment.MaxPageSize),
	}

	// The review policy is always attached: the switch can flip at any time, so
	// the decision cannot be frozen at startup. The spam filter is one of its
	// inputs and may be absent.
	var spamFilter comment.Moderator
	if filter, ok := newSpamModerator(a.cfg, a.logger); ok {
		spamFilter = filter
	}
	commentOptions = append(commentOptions, comment.WithModerator(reviewPolicy{
		spam:        spamFilter,
		autoApprove: a.readAutoApprove,
		logger:      a.logger,
	}))

	// Notifications are queued, not sent inline: approving a comment must not
	// wait for an SMTP handshake, and a mail server that is down must not turn
	// an approval into an error. The notifier is always attached and decides
	// per comment: an install with mail switched off simply sends nothing.
	commentOptions = append(commentOptions, comment.WithNotifier(commentNotifier{
		queue:    a.queue,
		logger:   a.logger,
		site:     a.cfg.Mail.SiteName,
		siteURL:  a.cfg.Mail.SiteURL,
		settings: a.readMailSettings,
	}))

	comments, err := comment.NewService(comment.NewPostgresRepository(a.db), commentOptions...)
	if err != nil {
		return fmt.Errorf("build comment service: %w", err)
	}
	a.comments = comments

	counts, err := count.NewService(count.NewPostgresRepository(a.db))
	if err != nil {
		return fmt.Errorf("build count service: %w", err)
	}
	a.counts = counts

	likes, err := like.NewService(like.NewPostgresRepository(a.db))
	if err != nil {
		return fmt.Errorf("build like service: %w", err)
	}
	a.likes = likes
	return nil
}

// buildLocation creates the geolocation module when an AMap key is configured.
// Without a key there is no client, no service and no route, which is the safe
// default for a deployment that never signed up for one.
func (a *app) buildLocation() error {
	if a.cfg.Location.AMapKey == "" {
		// Said out loud on purpose: without this line, a missing key looks
		// exactly like a broken client — the route answers 404 and nothing
		// anywhere mentions why.
		a.logger.Warn("location disabled: AMAP_KEY is not set")
		return nil
	}

	client, err := amap.New(amap.Config{
		Key:     a.cfg.Location.AMapKey,
		Secret:  a.cfg.Location.AMapSecret,
		Timeout: a.cfg.Location.Timeout,
	})
	if err != nil {
		return fmt.Errorf("build amap client: %w", err)
	}

	service, err := location.NewService(
		amapLocator{client: client},
		location.WithOwner(a.cfg.Location.OwnerLabel, location.Coordinates{
			Latitude:  a.cfg.Location.OwnerLat,
			Longitude: a.cfg.Location.OwnerLng,
		}),
		location.WithCacheTTL(a.cfg.Location.CacheTTL),
		location.WithSelfLookup(a.cfg.Location.AllowSelfLookup),
		location.WithOffset(a.cfg.Location.OffsetLat, a.cfg.Location.OffsetLng),
		location.WithDebugIP(a.cfg.Location.DebugIP),
	)
	if err != nil {
		return fmt.Errorf("build location service: %w", err)
	}
	a.location = service
	a.locationConfig = location.HTTPConfig{TrustForwardedFor: a.cfg.Location.TrustForwardedFor}
	a.logger.Info("location enabled",
		slog.String("owner", a.cfg.Location.OwnerLabel),
		slog.Bool("signed", a.cfg.Location.AMapSecret != ""),
		slog.Bool("trustForwardedFor", a.cfg.Location.TrustForwardedFor),
		slog.String("debugIP", a.cfg.Location.DebugIP),
		slog.Any("offset", []float64{a.cfg.Location.OffsetLat, a.cfg.Location.OffsetLng}),
	)
	return nil
}

// readAutoApprove adapts the admin service to the review policy's optional
// input: before the admin service exists, nothing is auto-approved.
func (a *app) readAutoApprove(ctx context.Context) (bool, error) {
	if a.autoApprove == nil {
		return false, nil
	}
	return a.autoApprove(ctx)
}

// readMailSettings hands the notifier the settings row as it stands now, so a
// change made through the API applies to the next message rather than the next
// restart.
func (a *app) readMailSettings(ctx context.Context) (mail.Settings, error) {
	settings, _, err := a.mail.Load(ctx)
	return settings, err
}

// serve mounts every module's routes and blocks until SIGINT/SIGTERM or a fatal
// serve error.
func (a *app) serve() error {
	server := &http.Server{
		Addr:              a.cfg.HTTP.Addr,
		Handler:           a.router(),
		ReadHeaderTimeout: a.cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       a.cfg.HTTP.ReadTimeout,
		WriteTimeout:      a.cfg.HTTP.WriteTimeout,
		IdleTimeout:       a.cfg.HTTP.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(a.logger.Handler(), slog.LevelError),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// buffered so the serving goroutine never blocks if serve has already moved on
	serveErr := make(chan error, 1)
	go func() {
		a.logger.Info("http server listening",
			slog.String("addr", a.cfg.HTTP.Addr),
			slog.String("env", a.cfg.Env),
			slog.String("version", version),
			slog.String("commit", commit),
			slog.String("build_time", buildTime),
		)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	case <-ctx.Done():
		a.logger.Info("shutdown signal received", slog.Duration("grace", a.cfg.HTTP.ShutdownTimeout))
	}

	// Stop accepting new connections and let in-flight requests finish. The
	// context is detached from ctx because ctx is already cancelled.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		// Force close so a stuck connection cannot keep the process alive.
		if closeErr := server.Close(); closeErr != nil {
			a.logger.Error("force close failed", slog.Any("error", closeErr))
		}
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	a.logger.Info("server stopped")
	return nil
}

// router owns health probes, the 404 fallback and the middleware stack; each
// module mounts its own routes through the callback, so it never needs to know
// about middleware.
func (a *app) router() http.Handler {
	return httpkit.NewRouter(a.logger,
		httpkit.RouterConfig{
			RequestTimeout: a.cfg.HTTP.RequestTimeout,
			CORS:           httpkit.CORSConfig{AllowedOrigins: a.cfg.HTTP.CORSOrigins},
		},
		func(mux *http.ServeMux) {
			comment.RegisterRoutes(mux, a.logger, a.comments, comment.HTTPConfig{
				MaxBodyBytes:    a.cfg.HTTP.MaxBodyBytes,
				AdminToken:      a.cfg.Admin.Token,
				AdminAuthorizer: a.admin.AuthorizeRequest,
				Auditor:         a.audit,
				Idempotency:     a.idempotency,
				OwnerEmails:     a.cfg.Comment.OwnerEmails,
				// Read per request: the owner key can be rotated without a
				// restart, and a rotation must take effect on the next comment.
				OwnerKey: func(ctx context.Context) (string, error) {
					settings, _, err := a.mail.Load(ctx)
					if err != nil {
						return "", err
					}
					return settings.OwnerKey, nil
				},
			})
			count.RegisterRoutes(mux, a.logger, a.counts, count.HTTPConfig{})
			like.RegisterRoutes(mux, a.logger, a.likes, like.HTTPConfig{})
			if a.location != nil {
				location.RegisterRoutes(mux, a.logger, a.location, a.locationConfig)
			}
			admin.RegisterRoutes(mux, a.logger, a.admin, admin.HTTPConfig{
				MaxBodyBytes: a.cfg.HTTP.MaxBodyBytes,
			})
		},
	)
}

// openDatabase opens the pool and applies the schema.
//
// The server and the operator commands share this path on purpose: a CLI that
// skipped migrations could write to a schema the server's queries do not
// expect, and "it worked when I created the account" would be the last thing
// anyone remembered.
func openDatabase(ctx context.Context, cfg *config.Config) (*sql.DB, error) {
	db, err := postgres.Open(ctx, postgres.Config{
		URL:             cfg.Database.URL,
		MaxOpenConns:    cfg.Database.MaxOpenConns,
		MaxIdleConns:    cfg.Database.MaxIdleConns,
		ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
	})
	if err != nil {
		return nil, err
	}

	// One ordered stream of files in database/migrations: a new table adds a
	// file there, and nothing here changes. The numbering carries the order,
	// so a module that alters another module's table is visible as a lower
	// number instead of a line someone has to place correctly.
	if err := database.Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// newLogger returns JSON logs in production (for log collectors) and readable
// text logs elsewhere.
func newLogger(env string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	var handler slog.Handler
	if env == config.EnvProduction {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		opts.Level = slog.LevelDebug
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	return slog.New(handler).With(slog.String("service", "pavo-server"))
}
