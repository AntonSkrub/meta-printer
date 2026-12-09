# MetaPrinter lifecycle

This guide covers a release from publishing to uninstalling it on a Linux machine with CUPS.

## 1. Publish a release (maintainer)

Pushing a tag that starts with `v` triggers the Publish workflow (`.github/workflows/release.yaml`). It runs the tests, builds the Linux binaries and creates a GitHub release containing:

- `meta-printer-linux-amd64.tar.gz`
- `meta-printer-linux-amd64.tar.gz.sha256`

```bash
git tag v0.1.3
git push origin v0.1.3
```

The archive contains `bin/` (`metad`, `metafilter`, `metatarget`), `install/cups/` (`install.sh`, `uninstall.sh`, `MetaPrinter.ppd`) and `install/systemd/` (`metad.service`, `meta-printer-target.service`).

## 2. Download

```bash
VERSION=v0.1.3
BASE=https://github.com/AntonSkrub/meta-printer/releases/download/$VERSION
curl -LO $BASE/meta-printer-linux-amd64.tar.gz
curl -LO $BASE/meta-printer-linux-amd64.tar.gz.sha256
sha256sum -c meta-printer-linux-amd64.tar.gz.sha256
tar -xzf meta-printer-linux-amd64.tar.gz
cd meta-printer-linux-amd64
```

## 3. Install

CUPS must be installed and running. Run the installer as your normal desktop user, not as root; it uses `sudo` for the system parts. Name the physical printer by CUPS queue (see `lpstat -v`) or by device URI:

```bash
bash install/cups/install.sh --target-queue HP_LaserJet
bash install/cups/install.sh --target-uri socket://192.168.1.100:9100
```

`--printer-name NAME` changes the MetaPrinter queue name (default `MetaPrinter`). The installer:

| Step | Location |
| --- | --- |
| CUPS filter | `/usr/lib/cups/filter/metafilter` |
| Target and language config | `/etc/meta-printer/target.json` |
| PPD | `/usr/share/ppd/meta-printer/MetaPrinter.ppd` |
| Shared database directory (setgid, group `lp`) | `/var/lib/meta-printer` |
| CUPS queue | `MetaPrinter` |
| Target service (root, applies the target at boot) | `/etc/systemd/system/meta-printer-target.service`, `/usr/local/sbin/metatarget` |
| Daemon and its user service | `/usr/local/bin/metad`, `~/.config/systemd/user/metad.service` |

It also adds your user to group `lp`; log out and back in for that to apply. Optionally make the queue your default: `lpoptions -d MetaPrinter`.

## 4. Configure

### Target printer and language

Edit `/etc/meta-printer/target.json` (root-owned). Use exactly one of `queue` or `uri`; `language` is optional (`en` default, or `de`):

```json
{"metaQueue": "MetaPrinter", "queue": "HP_LaserJet", "language": "de"}
```

- After changing the target, run `sudo systemctl restart meta-printer-target`.
- The filter reads `language` for every job, so a language change needs no restart. An invalid value makes the job fail.
- Rerunning `install.sh` with `--target-queue` or `--target-uri` overwrites this file, including `language`.

### Watched directories

`metad` runs per user and by default watches the `Documents`, `Downloads` and `Desktop` folders in the home directory (those that exist), including subdirectories. Mounted network storage can be watched too, if it generates file-open events on the client. The per-user configuration file is created by default at `~/.local/share/metad/meta-printer.yaml`; edit `WatchDirs` and the other settings there. Restart after configuration changes: `systemctl --user restart metad`.

## 5. Print

1. Open a PDF from a watched folder. `metad` records its path, inode, hash and PDF title in the database.
2. Print to **MetaPrinter**. The filter matches the job to a record and adds the filename and path to the PDF header (or a PostScript cover page), then forwards the job to the physical printer.
3. Matching order: inode, then file hash, then job title against filenames and PDF titles. If several records match, the most recent candidate is shown as a possible path with `Confidence: low`.
4. With no match, the CUPS job title is shown as the filename and the path as unavailable.
5. Records older than 24 hours are removed; reopen the file if its record has expired.

Troubleshooting: `systemctl --user status metad`, `lpstat -p MetaPrinter`, `journalctl -u cups`.

## 6. Update

Download and extract the new release, then rerun `install.sh`. Pass the target arguments again, or omit them to keep an existing `target.json`. Reopen PDFs afterwards so their titles are recorded.

## 7. Uninstall

From the extracted release:

```bash
bash install/cups/uninstall.sh
# custom queue name:
bash install/cups/uninstall.sh --printer-name NAME
```

The script asks two questions. Only `y` or `Y` counts as yes; anything else, an empty answer or closed input means no.

1. `Do you really want to uninstall MetaPrinter? [y/N]` — no cancels without changing anything.
2. `Also delete the configuration and database files? [y/N]` — asked only after the safety checks pass.

Before the second question the script checks that CUPS is running and that the queue is a MetaPrinter queue (its PPD references `metafilter`). Any failure aborts before anything is removed.

Always removed: the `metad` user service, the target service, the CUPS queue, `/usr/lib/cups/filter/metafilter`, `/usr/local/bin/metad`, `/usr/local/sbin/metatarget` and the PPD.

Removed only after answering `y`: `/etc/meta-printer/target.json`, the current user's `~/.local/share/metad/meta-printer.yaml` and `/var/lib/meta-printer/metadata.db` with its `-wal` and `-shm` files. The directories are removed if they end up empty. A custom `DatabaseDir` is not touched.

Never removed: other users' per-user configuration files, your membership in group `lp`, and other users' `metad` services, which must be stopped separately.
