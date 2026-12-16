// metad is the Meta-Printer metadata daemon.
//
// It watches configured directories using Linux inotify and records metadata
// (filename, full path, open timestamp) to a SQLite database whenever a
// supported document file is opened.  The CUPS metafilter reads this database
// to look up file metadata at print time.
//
// Usage:
//
//	metad [flags]
//
// Flags:
//
//	--path         application data directory (default: ~/.local/share/metad)
//	--watch-dirs   list of directories to watch
//	--log-level    log verbosity (-1 = trace … 5 = panic)
package main

import (
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/AntonSkrub/meta-printer/pkg/config"
	"github.com/AntonSkrub/meta-printer/pkg/database"
	"github.com/AntonSkrub/meta-printer/pkg/startup"
	"github.com/AntonSkrub/meta-printer/pkg/watcher"
	"github.com/valentin-kaiser/go-core/apperror"
	"github.com/valentin-kaiser/go-core/interruption"
)

const (
	cleanupInterval = time.Hour
	recordRetention = 24 * time.Hour
)

func main() {
	err := execute()
	if err != nil {
		log.Fatal().Err(err).Msg("metad failed")
	}
}

// execute wires and runs the daemon. It is separate from main so that the
// deferred panic handler runs before log.Fatal exits the process.
func execute() error {
	defer interruption.Catch()

	api.DisableConfigDir()
	apperror.ErrorHandler = func(err error, msg string) { //nolint:reassign
		log.Error().Err(err).Msg(msg)
	}
	config.Init()
	zerolog.SetGlobalLevel(zerolog.Level(config.Get().LogLevel))

	if !startup.Begin("metad", "daemon") {
		return nil
	}

	return run(config.Get())
}

// run starts the watcher and records open events until a termination signal
// arrives. Startup errors are returned so that the deferred cleanups still run.
func run(cfg config.Config) error {
	err := cfg.ValidateWatch()
	if err != nil {
		return apperror.NewError("validating watch directories failed").AddError(err)
	}

	dbPath := filepath.Join(cfg.DatabaseDir, cfg.DaemonDB.Name+".db")
	store, err := database.New(dbPath)
	if err != nil {
		return apperror.NewErrorf("opening database %q failed", dbPath).AddError(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Error().Err(err).Msg("metad: close database")
		}
	}()

	cleanupExpiredRecords(store)
	cleanupTicker := time.NewTicker(cleanupInterval)
	defer cleanupTicker.Stop()

	w, err := watcher.New()
	if err != nil {
		return apperror.NewError("creating watcher failed").AddError(err)
	}
	defer w.Stop()

	for _, dir := range cfg.WatchDirs {
		if err := w.Add(dir); err != nil {
			log.Warn().Err(err).Str("dir", dir).Msg("metad: cannot watch directory tree completely")
		} else {
			log.Debug().Str("dir", dir).Msg("metad: watching")
		}
	}

	w.Start()
	log.Info().Str("database", dbPath).Msg("metad: started")

	hashes := newFileHashCache()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)

	for {
		select {
		case ev := <-w.Events:
			hash, err := hashes.hash(ev.Path)
			if err != nil {
				log.Warn().Err(err).Str("path", ev.Path).Msg("metad: hash file")
			}
			title, err := hashes.title(ev.Path)
			if err != nil {
				log.Warn().Err(err).Str("path", ev.Path).Msg("metad: read PDF title")
			}

			if err := store.RecordOpen(ev.Name, ev.Path, hash, title, ev.DeviceID, ev.InodeNum); err != nil {
				log.Error().Err(err).Str("path", ev.Path).Msg("metad: record open")
			} else {
				log.Debug().Str("path", ev.Path).Msg("metad: recorded")
			}
		case err := <-w.Errors:
			log.Error().Err(err).Msg("metad: watcher error")
		case <-cleanupTicker.C:
			cleanupExpiredRecords(store)
		case <-sig:
			log.Info().Msg("metad: shutting down")
			return nil
		}
	}
}

func cleanupExpiredRecords(store *database.Store) {
	count, err := store.DeleteOpenedBefore(time.Now().UTC().Add(-recordRetention))
	if err != nil {
		log.Error().Err(err).Msg("metad: delete expired metadata")
		return
	}
	if count > 0 {
		log.Info().Int64("count", count).Msg("metad: deleted expired metadata")
	}
}
