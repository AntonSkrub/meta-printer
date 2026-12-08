#!/usr/bin/env bash
# Remove MetaPrinter components for the current desktop user.
# Configuration, databases, group memberships and other users' services remain.
set -euo pipefail
export LC_ALL=C

queue="MetaPrinter"
confirmed=0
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
	--yes)
		confirmed=1
		shift
		;;
	*)
		echo "Usage: $0 [--printer-name name] --yes" >&2
		exit 1
		;;
	esac
done

if [[ ! "${queue}" =~ ^[A-Za-z0-9_.-]+$ || "${queue}" == -* ]]; then
	echo "Error: invalid printer queue name." >&2
	exit 1
fi
if (( ! confirmed )); then
	echo "Removes the ${queue} MetaPrinter queue, installed binaries and services for this user."
	echo "Database, configuration, other users' services and group membership are retained."
	echo "Rerun with --yes to confirm."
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
echo "MetaPrinter removed for this user. Configuration and database files were retained."
echo "Other users' metad services, if any, must be disabled separately."
