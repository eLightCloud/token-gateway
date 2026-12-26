#!/usr/bin/env bash
set -Eeuo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/deploy" "$work/scripts/release" "$work/bin"
cp "$root/deploy.sh" "$work/"
cp "$root/scripts/release/versioned-build.sh" "$work/scripts/release/"
cd "$work"
printf 'upstream\n' > VERSION
export PATH="$work/bin:$PATH"
cat > bin/docker <<'DOCKER'
#!/usr/bin/env bash
set -eu
if [[ "$*" == "compose version" ]]; then exit 0; fi
[[ "$*" == "compose -f "*"/deploy/docker-compose.dev.yml exec -T new-api /new-api --version" ]]
if [[ -f old-container ]]; then echo 1.0.0; else cat VERSION.lighting; fi
DOCKER
cat > bin/curl <<'CURL'
#!/usr/bin/env bash
set -eu
version=$(cat VERSION.lighting)
case "${!#}" in
    */api/status) if [[ -f old-status ]]; then version=1.0.0; fi ;;
    */api/version) if [[ -f old-version ]]; then version=1.0.0; fi ;;
    *) exit 2 ;;
esac
printf '{"success":true,"data":{"version":"%s"}}' "$version"
CURL
printf '#!/bin/sh\nexit 0\n' > bin/flock
chmod +x bin/*

# Stand in for the server-only runner. Read the same build input as Docker.
cat > deploy/rebuild-restart.sh <<'RUNNER'
#!/usr/bin/env bash
set -eu
if [[ ${1:-} == --help ]]; then
    echo help
    exit 0
fi
test "$(cat VERSION)" = upstream
printf '%s %s\n' "$(cat VERSION.lighting)" "${1:-local}" >> builds
if [[ -f fail ]]; then exit 23; fi
RUNNER

test "$(./deploy.sh --help)" = help
if ./deploy.sh 2>/dev/null; then exit 1; fi
test ! -e deploy/.lighting-version
touch deploy/docker-compose.dev.yml Dockerfile
echo pending > VERSION.lighting
if ./deploy.sh 2>/dev/null; then exit 1; fi
test "$(cat VERSION.lighting)" = pending
test ! -e deploy/.lighting-version
rm VERSION.lighting
./deploy.sh </dev/null
./deploy.sh --push
touch fail
status=0
./deploy.sh || status=$?
test "$status" = 23
test ! -e VERSION.lighting
rm fail
./deploy.sh
diff -u - builds <<'EXPECTED'
1.0.0 local
1.0.1 --push
1.0.2 local
1.0.3 local
EXPECTED

echo 1.0.9 > deploy/.lighting-version
mkdir deploy/.lighting-version.lock
if ./deploy.sh 2>/dev/null; then exit 1; fi
rmdir deploy/.lighting-version.lock
./deploy.sh
test "$(tail -1 builds)" = '1.0.10 local'
for problem in old-container old-status old-version; do
    touch "$problem"
    if ./deploy.sh 2>/dev/null; then exit 1; fi
    test ! -e VERSION.lighting
    test ! -e deploy/.lighting-version.lock
    rm "$problem"
done
test "$(cat deploy/.lighting-version)" = 1.0.13
echo invalid > deploy/.lighting-version
if ./deploy.sh 2>/dev/null; then exit 1; fi
test "$(cat deploy/.lighting-version)" = invalid
test "$(cat VERSION)" = upstream
test ! -e VERSION.lighting
test ! -e deploy/.lighting-version.lock
