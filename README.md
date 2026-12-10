# meta-printer
The Meta-Printer is a background application that intercepts print jobs and adds metadata (filename and filepath) to the print output without modifying the original document.

## Supported print formats

- **PDF:** a metadata header is overlaid at the top of the first page. It can cover existing content in the top margin; the original document is not modified.
- **PostScript:** a PostScript metadata cover page is prepended ahead of the original document.

The filter detects the format it receives, which may differ from the original job format after CUPS conversion. For example, an Okular PostScript job converted to PDF receives the PDF header.
The PDF header starts approximately 115 mm from the right edge and 5 mm from the top, with a fixed-width area ending approximately 10 mm from the right. Long paths wrap at spaces, hyphens or slashes when possible; long unbroken segments are split as needed. On narrow pages the area shrinks to preserve margins. Print scaling, page geometry and the printer's unprintable margins can affect its physical position or clip it.
If the metadata is too long to fit on the first PDF page or PostScript cover, the filter reports an error instead of silently cutting it off.

The original filename and path are included when the filter can match the job to a daemon database record. When multiple paths match, both the filename and possible path come from the most recently recorded candidate, labelled with `Confidence: low`; both may be incorrect. When no candidate exists or lookup fails, the filename uses the CUPS job title and the path is shown as unavailable.

The daemon caches hashes for unchanged files to prevent its own file reads from repeatedly triggering the watcher. SQLite waits briefly for concurrent writers. At startup and hourly thereafter, the daemon removes records opened more than 24 hours ago; cleanup may happen later if the daemon is stopped or busy. Reopen a PDF if its record has expired. SQLite normally reuses freed space rather than immediately shrinking the database file.

The daemon watches configured directories and their subdirectories, including directories created or moved into them later. Symbolic links to directories are not followed. Inotify cannot guarantee capturing file opens that happen before a newly created directory's watch is installed.

## Target printer

The physical printer is set in `/etc/meta-printer/target.json` (root-owned), with exactly one of `queue` (CUPS queue name) or `uri` (device URI):

```json
{"metaQueue": "MetaPrinter", "queue": "HP_LaserJet"}
```

`meta-printer-target.service` applies it to the MetaPrinter queue at boot, so end users never need `lpadmin` rights. After editing the file run `sudo systemctl restart meta-printer-target`.

### Metadata language

The metadata block defaults to English. To print it in German, add `"language": "de"` to `/etc/meta-printer/target.json`; use `"en"` for English. For example:

```json
{"metaQueue": "MetaPrinter", "queue": "HP_LaserJet", "language": "de"}
```

The filter reads the setting for each job. Invalid settings are reported and the print job fails rather than silently using the wrong language. Editing the target or reinstalling with target arguments may replace this file.

## Uninstall

From the extracted release, run `bash install/cups/uninstall.sh`, confirm with `y` or `Y` at "Do you really want to uninstall MetaPrinter? [y/N]" (anything else cancels without changes) to remove the current user's daemon service, the MetaPrinter queue, system target service and installed binaries. For a custom queue use `--printer-name NAME`; the script checks that its PPD uses `metafilter` before removing it. CUPS and the user systemd session must be running.

It then asks whether to also delete the configuration (/etc/meta-printer/target.json and the per-user ~/.local/share/metad/meta-printer.yaml) and database (/var/lib/meta-printer); answer y or Y to delete them, anything else keeps them. It always preserves other users' services and group membership. It does not remove other users' user services; stop those separately before uninstalling shared binaries. Review retained files before manually deleting anything.

## Identity and Matching Strategy

The project uses a hybrid identity model to map print jobs to file-open events:

1. Daemon-side canonical identity: `(device id, inode)` captured from Linux file metadata when `metad` sees an `IN_OPEN` event.
2. Print-time correlation: content hash when `metafilter` can read the source file.
3. Compatibility fallback: match the job title against a filename or embedded PDF title when stronger signals are unavailable.

Why this is necessary:

- Hashes can change between open and print if a file is edited.
- Inode and device are usually stable across in-place edits and renames.
- CUPS does not reliably provide original source inode metadata to filters, so inode alone cannot solve print-time matching.

Current practical behavior in `metafilter`:

1. Try `(device id, inode)` lookup when the input path can be stat-ed.
2. If no inode match, try file-hash lookup. Identical hashes at multiple recorded paths are ambiguous.
3. If still no match, compare the CUPS job title with recorded filenames and PDF titles. Multiple matching paths are ambiguous.

For either kind of ambiguity, the filter logs the ambiguity and displays the most recently recorded candidate as a low-confidence possible path. It does not mark that guessed record as printed. A recorded open may come from a background process or the daemon itself, not the viewer; different files can have the same title. Recency does not prove which file was printed.

The daemon reads PDF titles when files are opened and caches them along with file hashes for unchanged files. Existing database records are retained but do not gain titles automatically: reopen a PDF in a watched directory after upgrading to record its title. A unique title or hash is still only a best-effort match, not proof of identity: another indistinguishable file might not have a current record.

CUPS filter arguments contain the job ID, user, job title and options, but do not generally identify the originating document path or viewer process. Intermediate filters receive converted data through standard input. The inotify events used by the daemon do not identify the process that opened a file; a file-descriptor close also does not prove a document was closed in a viewer. Reliable correlation of identical copies requires additional evidence from the submitting application or its print request.


## Jumpstart Prompt

The idea is to implement an application that intercepts print jobs and adds a few lines, or a new page containing metadata about the file (filename, filepath), at the beginning of the document. To ensure the original document remains unchanged, the application should create a temporary file that includes the metadata and the original content. Once the print job is completed, the temporary file can be deleted to free up space and maintain privacy.

To improve the user experience, it would be great if this could then be registered as a default printer, so that users do not have to actively think about it. Should that not be possible, the application should at least be set up as a "named printer" that users can select when printing documents.

Some key requirements for the Meta-Printer application include:
- Use golang for implementation
- The application should be designed to run as a background service on a Linux (Debian 13) OS
- The application should be compatible with common document formats such as PDF, DOCX, and TXT.
    - It should also support popular applications like LibreOffice, Acrobat, and Mousepad.



Here is a rough draft of what the architecture of the Meta-Printer application might look like:
                  User
                    │
              Double-click file
                    │
        +--------------------------+
        | Metadata Daemon          |
        | (runs in background)     |
        +--------------------------+
          │                  │
          │ Launches app     │ Stores metadata
          ▼                  ▼
    LibreOffice          Metadata DB
    Acrobat              (SQLite)
    Mousepad
    ...
          │
          ▼
       Ctrl+P
          │
          ▼
    MetaPrinter (CUPS)
          │
          ▼
    Print Filter
          │
          ▼
    Looks up metadata
          │
          ▼
    Creates printable copy
          │
          ▼
      Real printer
