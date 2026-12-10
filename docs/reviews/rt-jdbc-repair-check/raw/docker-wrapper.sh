#!/bin/bash
if [ "$1" = run ]; then shift; exec /opt/homebrew/bin/docker run --label jago-jdbc-check "$@"; fi
exec /opt/homebrew/bin/docker "$@"
