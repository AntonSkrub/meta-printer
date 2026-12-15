// metafilter is a CUPS print filter that adds document metadata
// (filename and filepath) to every intercepted print job.
//
// CUPS invokes the filter as:
//
//	metafilter job-id user title copies options [filename]
//
// If filename is provided the input is read from that file; otherwise stdin
// is used. The processed document is written to stdout.
//
// The filter looks up richer metadata (original file path) from the metadata
// daemon's SQLite database at /var/lib/meta-printer/<config.Get().DaemonDB.Name>.db.
//
// The filter detects the format of its input stream: PDF receives metadata
// overlaid on the first page, while PostScript receives a cover page.
// CUPS CONTENT_TYPE describes the original job, which can differ from the
// input after an earlier filter converts it.
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/AntonSkrub/meta-printer/pkg/config"
	"github.com/AntonSkrub/meta-printer/pkg/database"
	"github.com/AntonSkrub/meta-printer/pkg/filter"
	"github.com/valentin-kaiser/go-core/apperror"
	"github.com/valentin-kaiser/go-core/flag"
	"github.com/valentin-kaiser/go-core/interruption"
	"github.com/valentin-kaiser/go-core/version"
)

const (
	cupsSpoolDir = "/var/spool/cups"
	// CUPS passes job-id, user, title, copies and options, and optionally a file.
	titleArgIndex    = 3
	filenameArgIndex = 6
	minArgCount      = filenameArgIndex
)

func main() {
	defer interruption.Catch()

	apperror.ErrorHandler = func(err error, msg string) { //nolint:reassign
		log.Error().Err(err).Msg(msg)
	}
	config.Init()

	if flag.Help {
		flag.PrintHelp()
		return
	}

	if flag.Version {
		log.Info().Str("version", version.String()).Msg("metafilter")
		fmt.Print(version.String())
		return
	}

	log.Info().Msgf("=== Meta-Printer filter %s ===", version.String())
	if flag.Debug {
		log.Debug().Msgf("[Init] running in debug mode")
		log.Debug().Msgf("[App] data path: %s", flag.Path)

		log.Debug().Msgf("[Git] git tag: %s", version.GitTag)
		log.Debug().Msgf("[Git] git commit: %s", version.GitCommit)
		log.Debug().Msgf("[Git] git short: %s", version.GitShort)
		log.Debug().Msgf("[Git] build date: %s", version.BuildDate)
		log.Debug().Msgf("[Runtime] version: %s %s", version.GoVersion, version.Platform)

		for _, mod := range version.Modules {
			log.Debug().Msgf("[Module] %s %s %s", mod.Path, mod.Version, mod.Sum)
		}
	}

	// CUPS passes exactly 5 or 6 positional arguments (plus argv[0]).
	if len(os.Args) < minArgCount {
		log.Info().Msg("Usage: metafilter job-id user title copies options [filename]")
		fail("arguments", apperror.NewErrorf("expected 5 or 6 arguments, got %d", len(os.Args)-1))
	}

	// argv[1] job-id, argv[2] user, argv[3] title, argv[4] copies,
	// argv[5] options, argv[6] (optional) filename.
	// user := os.Args[2]
	title := os.Args[titleArgIndex]

	// Open input: file argument takes precedence over stdin.
	input, closeInput, sourcePath, err := openInput(os.Args)
	if err != nil {
		fail("open input", err)
	}
	defer closeInput()

	meta := buildMetadata(title, input, sourcePath)
	target, err := config.LoadTarget(config.DefaultTargetPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fail("read metadata language", err)
		}
	} else {
		meta.Language = target.Language
	}

	// CONTENT_TYPE describes the original job, not necessarily this input.
	contentType := os.Getenv("CONTENT_TYPE")

	if err := filter.Prepend(contentType, meta, input, os.Stdout); err != nil {
		closeInput()
		fail("prepend metadata", err)
	}
}

// fail reports err in the format cupsd expects on stderr and exits non-zero so
// CUPS marks the job failed instead of printing an empty document.
func fail(what string, err error) {
	fmt.Fprintf(os.Stderr, "ERROR: metafilter: %s: %v\n", what, err)
	os.Exit(1)
}

// openInput returns a reader for the print-job content.
// If argv[6] is provided and non-empty, the file is opened; otherwise stdin
// is returned. The returned closer must be called when done.
func openInput(args []string) (io.Reader, func(), string, error) {
	if len(args) > filenameArgIndex && args[filenameArgIndex] != "" {
		trustedPath, err := resolveTrustedCupsSpoolPath(args[filenameArgIndex])
		if err != nil {
			return nil, func() {}, "", err
		}

		f, err := openTrustedSpoolFile(filepath.Dir(trustedPath), filepath.Base(trustedPath))
		if err != nil {
			return nil, func() {}, "", apperror.NewErrorf("opening CUPS spool file %q failed", trustedPath).AddError(err)
		}
		return f, func() {
			if err := f.Close(); err != nil {
				log.Error().Err(err).Str("path", trustedPath).Msg("metafilter: close input file")
			}
		}, trustedPath, nil
	}
	return os.Stdin, func() {}, "", nil
}

// resolveTrustedCupsSpoolPath validates the CUPS filename without listing the
// spool directory. The file itself is opened separately with symlinks rejected.
func resolveTrustedCupsSpoolPath(path string) (string, error) {
	return validateSpoolPath(path, cupsSpoolDir)
}

func validateSpoolPath(path, spoolDir string) (string, error) {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return "", apperror.NewErrorf("input path must be absolute: %q", path)
	}

	if filepath.Dir(clean) != spoolDir {
		return "", apperror.NewErrorf("input path must be inside %s: %q", spoolDir, path)
	}

	return clean, nil
}

type matchStatus int

const (
	matchError matchStatus = iota
	matchFound
	matchAmbiguous
	matchNotFound
)

type matchResult struct {
	status matchStatus
	record *database.FileMetadata
	err    error
}

// buildMetadata constructs metadata for a print job, labelling ambiguous paths.
func buildMetadata(title string, input io.Reader, sourcePath string) *filter.Metadata {
	meta := &filter.Metadata{
		Filename:   filepath.Base(title),
		PathStatus: filter.PathLookupError,
		PrintTime:  time.Now(),
	}

	cfg := config.Get()

	store, err := database.New(filepath.Join(cfg.DatabaseDir, config.Get().DaemonDB.Name+".db"))
	if err != nil {
		log.Warn().Err(err).Msg("metafilter: open metadata database")
		return meta
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Error().Err(err).Msg("metafilter: close database")
		}
	}()

	return metadataForMatch(store, meta, title, lookupMetadata(store, title, input, sourcePath))
}

func metadataForMatch(store *database.Store, meta *filter.Metadata, title string, result matchResult) *filter.Metadata {
	switch result.status {
	case matchFound:
		if result.record == nil {
			log.Error().Msg("metafilter: metadata match has no record")
			meta.PathStatus = filter.PathLookupError
			return meta
		}
		meta.Filename = result.record.Filename
		meta.Filepath = result.record.Filepath
		meta.PathStatus = filter.PathKnown
		if err := store.MarkPrinted(result.record.ID); err != nil {
			log.Error().Err(err).Msg("metafilter: mark printed")
		}
	case matchAmbiguous:
		if result.record == nil {
			meta.PathStatus = filter.PathAmbiguous
		} else {
			meta.Filename = result.record.Filename
			meta.Filepath = result.record.Filepath
			meta.PathStatus = filter.PathPossible
		}
		log.Warn().Err(result.err).Str("title", title).Msg("metafilter: ambiguous metadata match")
	case matchNotFound:
		meta.PathStatus = filter.PathNoMatch
	case matchError:
		meta.PathStatus = filter.PathLookupError
		log.Error().Err(result.err).Msg("metafilter: metadata lookup")
	default:
		meta.PathStatus = filter.PathLookupError
		log.Error().Int("status", int(result.status)).Msg("metafilter: invalid metadata match status")
	}
	return meta
}

func lookupMetadata(store *database.Store, title string, input io.Reader, sourcePath string) matchResult {
	if sourcePath != "" {
		sourceHash := ""
		if rs, ok := input.(io.ReadSeeker); ok {
			if b, err := io.ReadAll(rs); err != nil {
				log.Warn().Err(err).Str("path", sourcePath).Msg("metafilter: read input for hash")
			} else {
				sourceHash = hashBytes(b)
			}
			if _, err := rs.Seek(0, io.SeekStart); err != nil {
				log.Warn().Err(err).Str("path", sourcePath).Msg("metafilter: rewind input after hash")
				sourceHash = ""
			}
		}

		if deviceID, inodeNum, err := statIdentity(sourcePath); err != nil {
			log.Warn().Err(err).Str("path", sourcePath).Msg("metafilter: stat input")
		} else if record, err := store.LookupByDevInode(deviceID, inodeNum); err == nil {
			return matchResult{status: matchFound, record: record}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return matchResult{status: matchError, err: apperror.NewError("looking up database record by inode failed").AddError(err)}
		}

		if sourceHash != "" {
			if record, err := store.LookupByFileHash(sourceHash); err == nil {
				return matchResult{status: matchFound, record: record}
			} else if errors.Is(err, database.ErrAmbiguousFileHash) {
				return matchResult{status: matchAmbiguous, record: record, err: err}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return matchResult{status: matchError, err: apperror.NewError("looking up database record by file hash failed").AddError(err)}
			}
		}
	}

	record, err := store.LookupByJobTitle(title)
	if err != nil {
		if errors.Is(err, database.ErrAmbiguousJobTitle) {
			return matchResult{status: matchAmbiguous, record: record, err: err}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return matchResult{status: matchError, err: apperror.NewError("looking up database record by job title failed").AddError(err)}
		}
		return matchResult{status: matchNotFound}
	}
	return matchResult{status: matchFound, record: record}
}

func hashBytes(data []byte) string {
	h := sha256.New()
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
