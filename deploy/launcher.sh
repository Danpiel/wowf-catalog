#!/bin/sh
# Keeps the catalog running on the newest build of its GitHub branch, with no credentials.
#
# CI (.github/workflows/build.yml) tests every commit of main and publishes its build as the release
# build-<first 12 digits of the commit>: the server and the offline tests, static Linux binaries for amd64 and arm64,
# gzipped, with SHA256SUMS. Every WOWF_POLL seconds this launcher reads the branch's commit from GitHub's public
# smart-HTTP ref list (git's own, with no API rate limit), which also lists the build tags. Once a newer commit has
# its build, the launcher downloads it, checks the sums, runs the tests once more here, and starts the new server
# beside the running one on the same port (SO_REUSEPORT). When the new server says it is ready (WOWF_READY_FILE),
# the old one gets SIGTERM. A build whose tests fail or whose server does not come up is left alone, and the old
# server keeps running.
#
# Stock alpine (busybox sh, wget, sha256sum, gunzip). Kubernetes mounts this file from a ConfigMap (deploy/apply.sh).
# With WOWF_LAUNCHER_LIB=1 it only defines its functions (the tests source it).

REPO=${WOWF_REPO:-Danpiel/wowf-catalog}
BRANCH=${WOWF_BRANCH:-main}
WORK=${WOWF_WORK:-/work}
PORT=${WOWF_PORT:-8080}
POLL=${WOWF_POLL:-120}
READY_TIMEOUT=${WOWF_READY_TIMEOUT:-180}
TEST_TIMEOUT=${WOWF_TEST_TIMEOUT:-300}
# (another address only for trying the launcher against a stand-in for GitHub)
GITHUB=${WOWF_GITHUB:-https://github.com}
UA="wowf-launcher (+https://github.com/$REPO)"

RELEASES=$WORK/releases
CACHE=$WORK/cache

log() { echo "launcher: $*"; }

arch() {
	case $(uname -m) in
	x86_64 | amd64) echo amd64 ;;
	aarch64 | arm64) echo arm64 ;;
	*) return 1 ;;
	esac
}

# ref_sha REF: the commit of REF (refs/heads/main, refs/tags/build-…) in a smart-HTTP ref list on stdin: pkt-lines,
# each "<4 hex digits: length><sha> <ref>[\0caps]\n", with "0000" between sections.
ref_sha() {
	tr '\000' '\n' | sed -n "s|^.*\([0-9a-f]\{40\}\) $1\$|\1|p" | head -n 1
}

# refs: the repository's ref list, as git reads it.
refs() {
	wget -q -T 30 -U "$UA" -O - "$GITHUB/$REPO.git/info/refs?service=git-upload-pack"
}

short() { echo "$1" | cut -c1-12; }

# fetch COMMIT: downloads the commit's build into $RELEASES/COMMIT (wowf, wowf-tests) and checks it against the
# release's SHA256SUMS. Fails with 2 when the files do not match their sums, 1 when a download or the unpacking failed.
fetch() {
	dest=$RELEASES/$1
	[ -x "$dest/wowf" ] && [ -x "$dest/wowf-tests" ] && return 0
	tmp=$dest.tmp
	rm -rf "$tmp" && mkdir -p "$tmp" || return 1
	base=$GITHUB/$REPO/releases/download/build-$(short "$1")
	for f in SHA256SUMS "wowf-linux-$ARCH.gz" "wowf-tests-linux-$ARCH.gz"; do
		if ! wget -q -T 120 -U "$UA" -O "$tmp/$f" "$base/$f"; then
			log "download of $base/$f failed"
			rm -rf "$tmp"
			return 1
		fi
	done
	if ! check_sums "$tmp"; then
		log "build of $(short "$1") does not match its SHA256SUMS"
		rm -rf "$tmp"
		return 2
	fi
	gunzip -c "$tmp/wowf-linux-$ARCH.gz" >"$tmp/wowf" &&
		gunzip -c "$tmp/wowf-tests-linux-$ARCH.gz" >"$tmp/wowf-tests" &&
		chmod 0755 "$tmp/wowf" "$tmp/wowf-tests" &&
		rm -f "$tmp"/*.gz &&
		rm -rf "$dest" &&
		mv "$tmp" "$dest" || {
		rm -rf "$tmp"
		return 1
	}
}

# check_sums DIR: both of this machine's files are in DIR/SHA256SUMS and match it.
check_sums() {
	(
		cd "$1" || exit 1
		grep -E "^[0-9a-f]{64}  (wowf|wowf-tests)-linux-$ARCH\.gz\$" SHA256SUMS >sums || exit 1
		[ "$(wc -l <sums)" -eq 2 ] || exit 1
		sha256sum -c sums >/dev/null 2>&1
	)
}

# selftest COMMIT: the build's offline tests, with nothing of the live server's environment (they make their own
# folders and servers).
selftest() {
	mkdir -p "$WORK/tmp"
	out=$WORK/tests-$(short "$1").log
	if env -i PATH="$PATH" HOME=/tmp TMPDIR="$WORK/tmp" timeout "$TEST_TIMEOUT" \
		"$RELEASES/$1/wowf-tests" -test.count=1 -test.timeout="${TEST_TIMEOUT}s" >"$out" 2>&1; then
		rm -f "$out"
		rm -rf "$WORK/tmp"/*
		return 0
	fi
	log "tests of $(short "$1") failed:"
	tail -c 4000 "$out"
	rm -f "$out"
	rm -rf "$WORK/tmp"/*
	return 1
}

# alive PID: the process runs (a finished child that is not reaped yet counts as gone).
alive() {
	[ -n "$1" ] && kill -0 "$1" 2>/dev/null || return 1
	state=$(sed -n 's/^[0-9]* ([^)]*) \([A-Z]\).*/\1/p' "/proc/$1/stat" 2>/dev/null)
	[ "$state" != Z ]
}

# stop PID: SIGTERM, then SIGKILL after 20 seconds.
stop() {
	[ -n "$1" ] || return 0
	kill -TERM "$1" 2>/dev/null
	i=0
	while alive "$1" && [ $i -lt 40 ]; do
		sleep 0.5
		i=$((i + 1))
	done
	alive "$1" && kill -KILL "$1" 2>/dev/null
	wait "$1" 2>/dev/null
	return 0
}

# start COMMIT: starts the build's server and waits until it is ready; sets STARTED to its pid ("" if it failed).
start() {
	STARTED=
	ready=$WORK/ready-$(short "$1")-$$
	rm -f "$ready"
	WOWF_COMMIT=$1 WOWF_CACHE=$CACHE WOWF_PORT=$PORT WOWF_READY_FILE=$ready "$RELEASES/$1/wowf" &
	pid=$!
	waited=0
	while [ $waited -lt $((READY_TIMEOUT * 2)) ]; do
		if [ -e "$ready" ]; then
			rm -f "$ready"
			STARTED=$pid
			return 0
		fi
		if ! alive "$pid"; then
			wait "$pid"
			log "server of $(short "$1") exited with $? before it was ready"
			return 1
		fi
		sleep 0.5
		waited=$((waited + 1))
	done
	log "server of $(short "$1") was not ready in ${READY_TIMEOUT}s"
	stop "$pid"
	return 1
}

prune() {
	for d in "$RELEASES"/*; do
		[ -e "$d" ] || continue
		[ "$(basename "$d")" = "$1" ] || rm -rf "$d"
	done
}

PID=
COMMIT=
BAD=
TRIES=
WAITING=
STOPPING=

bad() { case " $BAD " in *" $1 "*) return 0 ;; esac; return 1; }

tries() { echo "$TRIES" | tr ' ' '\n' | grep -c "^$1\$"; }

# give_up COMMIT: one more failed try of the build; the third one leaves it alone.
give_up() {
	TRIES="$TRIES $1"
	if [ "$(tries "$1")" -ge 3 ]; then
		BAD="$BAD $1"
		log "giving up on $(short "$1")"
	fi
}

deploy() {
	log "deploying $(short "$1")"
	fetch "$1"
	case $? in
	0) ;;
	2)
		give_up "$1"
		return
		;;
	*) return ;; # (a download that failed is tried again at the next check)
	esac
	if ! selftest "$1"; then
		BAD="$BAD $1"
		rm -rf "${RELEASES:?}/$1"
		return
	fi
	if ! start "$1"; then
		# (a fresh pod's first start also waits on GitHub, so a build gets three tries before it is given up)
		give_up "$1"
		return
	fi
	old=$PID
	PID=$STARTED
	COMMIT=$1
	stop "$old"
	prune "$1"
	log "now running $(short "$1")"
}

check() {
	if [ -n "$PID" ] && ! alive "$PID"; then
		wait "$PID"
		log "server of $(short "$COMMIT") exited with $?; starting it again"
		PID=
		start "$COMMIT" && PID=$STARTED
	fi
	list=$(refs | tr '\000' '\n') && [ -n "$list" ] || {
		log "could not read $REPO@$BRANCH"
		return
	}
	head=$(echo "$list" | ref_sha "refs/heads/$BRANCH")
	if [ -z "$head" ]; then
		log "branch $BRANCH not found in $REPO"
		return
	fi
	[ "$head" = "$COMMIT" ] && return
	bad "$head" && return
	if [ -z "$(echo "$list" | ref_sha "refs/tags/build-$(short "$head")")" ]; then
		# CI has not published this commit's build (yet: it takes a few minutes; or its tests failed)
		[ "$WAITING" = "$head" ] || log "waiting for the build of $(short "$head")"
		WAITING=$head
		return
	fi
	deploy "$head"
}

main() {
	ARCH=$(arch) || {
		log "no build for $(uname -m)"
		exit 1
	}
	mkdir -p "$RELEASES" "$CACHE" || exit 1
	trap 'STOPPING=1' TERM INT
	log "watching $REPO@$BRANCH every ${POLL}s (linux/$ARCH)"
	while [ -z "$STOPPING" ]; do
		check
		# quick retries until a server runs, then the normal pace
		wait_for=$POLL
		[ -n "$PID" ] || wait_for=15
		i=0
		while [ $i -lt "$wait_for" ] && [ -z "$STOPPING" ]; do
			sleep 1
			i=$((i + 1))
		done
	done
	stop "$PID"
	log "stopped"
}

[ "${WOWF_LAUNCHER_LIB:-}" = 1 ] || main
