#!/bin/sh
set -eu
cd "$(dirname "$0")"

# The local linker rejects the architecture list in the macOS 27 SDK.
tools=/Library/Developer/CommandLineTools
sdk="$tools/SDKs/MacOSX26.5.sdk"
if [ "$(uname -s)" = Darwin ] && [ -d "$sdk" ] &&
   [ -z "${SDKROOT:-}" ] && [ -z "${DEVELOPER_DIR:-}" ]; then
    export DEVELOPER_DIR="$tools" SDKROOT="$sdk"
    echo "Building with $SDKROOT"
fi

# Check common loopback addresses before rebuilding. The app validates custom binds.
addr=${CHESSLAB_ADDR:-127.0.0.1:8787}
host=${addr%:*}
port=${addr##*:}
case "$host" in
    '[::1]') host=::1 ;;
    localhost|127.0.0.1) ;;
    *) host= ;;
esac
case "$port" in ''|*[!0-9]*) host= ;; esac
if [ -n "$host" ] && command -v nc >/dev/null && nc -z "$host" "$port" 2>/dev/null; then
    echo "Address $addr is in use. Stop the existing server first, then rerun ./run.sh." >&2
    exit 1
fi

make build
exec ./bin/chesslab
