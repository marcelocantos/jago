#!/bin/sh
# Rebuilds the round 10 seeds and sweeps them. Jars land under scratch-root.
set -eu
root="$(scratch-root)"
dest="$root/jago-review-t4r10-run"
exec python3 "$(dirname "$0")/pack.py" "$dest"
