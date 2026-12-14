# Meta-Printer project and session context

This document summarizes the project and the context available in the development session. Session paths and machine details are specific to the environment in which this document was written; they are not application install paths.

## Project overview

Meta-Printer is a Go application for Linux and CUPS. It records file metadata when files are opened and uses that information to add the source filename and path to supported print jobs. It does not modify the original document.

The current filter supports:

- **PDF:** overlays metadata near the top of the first page.
- **PostScript:** prepends a metadata cover page.

The filter detects the format it receives, which may differ from the original document format after CUPS conversion. If metadata cannot fit, the filter reports an error instead of silently truncating it.

## Components

- `cmd/metad/`: background metadata daemon, file hash cache, and platform-specific cache implementations.
- `cmd/metafilter/`: CUPS filter, file identity and spool handling, with Linux-specific implementations and stubs for other platforms.
- `cmd/metatarget/`: utility used by the system target service to apply the configured physical printer.
- `pkg/config/`: configuration handling.
- `pkg/database/`: SQLite-backed metadata storage.
- `pkg/filter/`: print processing, including PDF and PostScript metadata output.
- `pkg/watcher/`: filesystem watching, with Linux-specific implementation and a stub.
- `install/cups/`: CUPS PPD and install/uninstall scripts.
- `install/systemd/`: daemon and system target service unit files.
- `docs/lifecycle.md`: release, install, configure, print, update, and uninstall guide.

## How matching works

The daemon watches configured directories and records file-open metadata, including Linux device/inode identity, content hashes, and PDF titles. At print time the filter tries, in order:

1. Device/inode identity, when it can stat the input path.
2. Content hash.
3. The CUPS job title against recorded filenames and PDF titles.

These are best-effort correlations, not proof of which document a user printed. If multiple candidates match, the filter may show the most recently recorded candidate as a low-confidence possible path. If nothing matches, it uses the CUPS job title as the filename and reports the path as unavailable.

The daemon caches hashes to avoid repeatedly reading unchanged files and removes records older than 24 hours at startup and periodically thereafter. The watcher follows configured directories and their subdirectories but does not follow directory symlinks.

## Configuration and runtime locations

The application locations documented by the project include:

- System target and language settings: `/etc/meta-printer/target.json`.
- Per-user daemon configuration: `~/.local/share/metad/meta-printer.yaml`.
- Shared SQLite database directory: `/var/lib/meta-printer`.
- Per-user daemon service: `~/.config/systemd/user/metad.service`.
- System target service: `/etc/systemd/system/meta-printer-target.service`.
- CUPS queue: `MetaPrinter` by default.

The physical printer is configured by exactly one of a CUPS `queue` or device `uri`. Metadata language defaults to English; German is also supported.

For complete operational details, see [lifecycle.md](lifecycle.md) and the project [README](../README.md).

## Technology and repository context

- Language: Go; `go.mod` declares Go 1.26 and toolchain Go 1.26.1.
- Database: SQLite via `modernc.org/sqlite`.
- PDF processing: `github.com/pdfcpu/pdfcpu`.
- Logging: `github.com/rs/zerolog`.
- Target platform: Linux with CUPS and systemd; the current development workspace is on Windows.
- Repository: `AntonSkrub/meta-printer`.
- Workspace path for this session: `C:\Work\Workspace\meta-printer`.

The project also includes tests for configuration, database behavior, filtering, filesystem watching, spool handling, and command utilities.

## Copilot chat/session storage for this session

The session directory reported by the current environment is:

`C:\Users\APaul\.copilot\session-state\416a9541-95c8-4761-b317-e9f4f5b75a3e\`

At the time it was inspected, it contained:

- `events.jsonl`
- `checkpoints\index.md`
- `workspace.yaml`
- `files\`
- `research\`
- Session lock/hold files

This is the Copilot session-state location for this particular session, not a Meta-Printer application data directory. The directory listing establishes the names present, but not the full contents or retention/synchronization behavior of those files.
