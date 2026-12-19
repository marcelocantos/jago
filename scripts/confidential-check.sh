#!/bin/bash
# Fail when a tracked file contains a term from the local confidential
# list. The list itself stays outside the repository.
set -euo pipefail

terms="${JAGO_CONFIDENTIAL_TERMS:-${HOME}/.config/jago/confidential-terms}"

if [ ! -f "$terms" ]; then
	echo "confidential-check: missing term list $terms" >&2
	exit 1
fi

mode=$(stat -f '%OLp' "$terms" 2>/dev/null || stat -c '%a' "$terms")
if [ "$mode" != "600" ]; then
	echo "confidential-check: $terms must be mode 600 (is $mode)" >&2
	exit 1
fi

patterns=$(mktemp)
hits=$(mktemp)
trap 'rm -f "$patterns" "$hits"' EXIT
# Skip blank lines and comments. Keep the terms out of this script.
awk 'NF && $0 !~ /^[[:space:]]*#/' "$terms" > "$patterns"
if [ ! -s "$patterns" ]; then
	echo "confidential-check: $terms has no terms" >&2
	exit 1
fi

# git grep searches tracked files. Print path:line only, never the term.
if git grep -I -n -i -F -f "$patterns" -- . >"$hits" 2>/dev/null; then
	echo "confidential-check: employer-identifying term in tracked files:" >&2
	cut -d: -f1,2 "$hits" >&2
	exit 1
fi
echo "confidential-check: clean"
