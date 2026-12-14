#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/bin"
cp run.sh "$tmp"
export PATH="$tmp/bin:$PATH"
export CHESSLAB_ADDR=127.0.0.1:8787
cat > "$tmp/bin/make" <<'MAKE'
#!/bin/sh
[ "$*" = build ] || exit 1
echo build >> actions
exit "$BUILD_STATUS"
MAKE
cat > "$tmp/bin/nc" <<'NC'
#!/bin/sh
exit "$PORT_STATUS"
NC
cat > "$tmp/bin/chesslab" <<'APP'
#!/bin/sh
echo launch >> actions
APP
chmod +x "$tmp/bin/"*

# An old binary is present in all three cases.
if PORT_STATUS=0 BUILD_STATUS=0 "$tmp/run.sh"; then exit 1; fi
test ! -e "$tmp/actions"
if PORT_STATUS=1 BUILD_STATUS=1 "$tmp/run.sh"; then exit 1; fi
test "$(cat "$tmp/actions")" = build
PORT_STATUS=1 BUILD_STATUS=0 "$tmp/run.sh"
test "$(cat "$tmp/actions")" = "$(printf 'build\nbuild\nlaunch')"
echo "Launch checks passed"
