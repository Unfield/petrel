package main

import (
	"log"
	"log/slog"
	"os"
	"strings"
	_ "time/tzdata" // time zones without the host's zoneinfo (calendar, second time zone)

	"github.com/Unfield/Tern/kit"
	"github.com/Unfield/Tern/logging"
	"github.com/Unfield/Tern/migrate"
	"github.com/Unfield/Tern/plugins/compress"
	"github.com/Unfield/Tern/plugins/health"
	"github.com/Unfield/Tern/plugins/requestlog"
	"github.com/Unfield/Tern/plugins/secure"

	"petrel/internal/app"
	"petrel/migrations"
)

func main() {
	// TERN_LOG_LEVEL and TERN_LOG_FORMAT set the level and format. Add
	// sinks, such as logging/otlp, to send the logs to a collector.
	logger := logging.New(logging.Options{})
	slog.SetDefault(logger)
	server, err := newServer(logger)
	if err != nil {
		log.Fatal(err)
	}
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

// newServer opens the app and assembles the server: main runs it, and the
// tests in main_test.go call it too.
func newServer(logger *slog.Logger) (*kit.App, error) {
	// Open reads the settings from the environment: see .env.example.
	a, err := app.Open(logger)
	if err != nil {
		return nil, err
	}
	var proxies []string
	if p := os.Getenv("TRUSTED_PROXIES"); p != "" {
		proxies = strings.Split(p, ",")
	}
	plugins := []kit.Plugin{
		migrate.Plugin(a.DB, migrations.FS),
		a.StartPlugin(),
		a.Jobs,
		a.Accounts,
		health.New(health.Check("database", a.DB.PingContext)),
		requestlog.New(requestlog.SkipAssets()),
		compress.New(),
		secure.New(secureOptions(a)...),
	}
	if a.OAuth != nil {
		plugins = append(plugins, a.OAuth)
	}
	return ternApp(
		kit.WithLogger(logger),
		// Behind a reverse proxy, set TRUSTED_PROXIES so rate limits and
		// the devices list see visitors' own addresses.
		kit.WithTrustedProxies(proxies...),
		kit.WithPlugins(plugins...),
		// Attached PDFs, videos and sound are shown from the page's own
		// memory (Lightbox.svelte), never as pages.
		kit.WithCSPSources("frame-src", "blob:"),
		kit.WithCSPSources("media-src", "blob:"),
		// Routes with `var Access = kit.SignedIn` send signed-out visitors to
		// the sign-in page.
		a.Accounts.Guard(),
		// The language shared with other apps (PETREL_SHARED_LANG_COOKIE)
		// comes first.
		kit.WithHook(a.Shared.Hook),
		kit.WithHook(app.BodyLimits),
	)
}

// secureOptions: with a file picker (PETREL_FILES) the picker's popup has
// to keep its opener, so Petrel allows popups to stay linked; pages still
// can't be reached by windows that open Petrel.
func secureOptions(a *app.App) []secure.Option {
	if a.Files == nil {
		return nil
	}
	return []secure.Option{secure.Header("Cross-Origin-Opener-Policy", "same-origin-allow-popups")}
}
