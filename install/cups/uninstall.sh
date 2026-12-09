#!/usr/bin/env bash
# Remove MetaPrinter components for the current desktop user.
# Asks for confirmation, then whether to also delete configuration and database files (default: keep).
# Group memberships and other users' services remain.
set -euo pipefail
export LC_ALL=C

queue="MetaPrinter"
while [[ $# -gt 0 ]]; do
	case "$1" in
	--printer-name)
		if [[ $# -lt 2 ]]; then
			echo "Error: --printer-name requires a queue name." >&2
			exit 1
		fi
		queue="$2"
		shift 2
		;;
	*)
		echo "Usage: $0 [--printer-name name]" >&2
		exit 1
		;;
	esac
done

if [[ ! "${queue}" =~ ^[A-Za-z0-9_.-]+$ || "${queue}" == -* ]]; then
	echo "Error: invalid printer queue name." >&2
	exit 1
fi
echo "Removes the ${queue} MetaPrinter queue, installed binaries and services for this user."
read -r -p "Do you really want to uninstall MetaPrinter? [y/N] " answer || answer=""
if [[ "${answer}" != y && "${answer}" != Y ]]; then
	echo "Uninstall cancelled; nothing was removed."
	exit 0
fi

status="$(lpstat -r)"
if [[ "${status}" != "scheduler is running" ]]; then
	echo "Error: CUPS scheduler is not running; no components were removed." >&2
	exit 1
fi
queue_exists=0
if lpstat -p "${queue}" >/dev/null 2>&1; then
	ppd="/etc/cups/ppd/${queue}.ppd"
	if ! sudo grep -Eq '^\*cupsFilter2?:.*metafilter' "${ppd}"; then
		echo "Error: ${queue} is not identifiable as a MetaPrinter queue; it was not removed." >&2
		exit 1
	fi
	queue_exists=1
fi

purge=0
read -r -p "Also delete the configuration and database files? [y/N] " answer || answer=""
if [[ "${answer}" == y || "${answer}" == Y ]]; then
	purge=1
fi

if [[ -f "${HOME}/.config/systemd/user/metad.service" ]]; then
	systemctl --user disable --now metad.service
	rm -f -- "${HOME}/.config/systemd/user/metad.service"
	systemctl --user daemon-reload
fi
if sudo test -f /etc/systemd/system/meta-printer-target.service; then
	sudo systemctl disable --now meta-printer-target.service
	sudo rm -f -- /etc/systemd/system/meta-printer-target.service
	sudo systemctl daemon-reload
fi

if (( queue_exists )); then
	sudo lpadmin -x "${queue}"
fi
sudo rm -f -- /usr/lib/cups/filter/metafilter /usr/local/bin/metad \
	/usr/local/sbin/metatarget /usr/share/ppd/meta-printer/MetaPrinter.ppd
if (( purge )); then
	sudo rm -f -- /etc/meta-printer/target.json /var/lib/meta-printer/metadata.db /var/lib/meta-printer/metadata.db-wal /var/lib/meta-printer/metadata.db-shm
	sudo rmdir --ignore-fail-on-non-empty /etc/meta-printer /var/lib/meta-printer
	rm -f -- "${HOME}/.local/share/metad/meta-printer.yaml"
	rmdir --ignore-fail-on-non-empty "${HOME}/.local/share/metad"
	echo "MetaPrinter removed for this user. Configuration and database files were deleted."
else
	echo "MetaPrinter removed for this user. Configuration and database files were retained."
fi
echo "Other users' metad services, if any, must be disabled separately."
