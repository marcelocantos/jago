#!/bin/bash
# Fail when a tracked file, or the message of a commit not yet pushed,
# contains a term from the local confidential list. The list itself
# stays outside the repository.
#
# The commits scanned are JAGO_CONFIDENTIAL_RANGE, by default
# origin/master..HEAD: what the next push of master would publish. A
# range that does not resolve is a failure, not a skip.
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

fail=0

# git grep searches tracked files. Print path:line only, never the term.
if git grep -I -n -i -F -f "$patterns" -- . >"$hits" 2>/dev/null; then
	echo "confidential-check: employer-identifying term in tracked files:" >&2
	cut -d: -f1,2 "$hits" >&2
	fail=1
fi

# Commit messages (subject, body and trailers) of the unpushed range.
# Print the commit only, never the term.
range="${JAGO_CONFIDENTIAL_RANGE:-origin/master..HEAD}"
if ! commits=$(git rev-list "$range" 2>/dev/null); then
	echo "confidential-check: cannot list commits in $range (set JAGO_CONFIDENTIAL_RANGE)" >&2
	exit 1
fi
n=0
for c in $commits; do
	n=$((n + 1))
	if git log -1 --format=%B "$c" | grep -q -i -F -f "$patterns"; then
		echo "confidential-check: employer-identifying term in the message of commit $(git log -1 --format=%h "$c")" >&2
		fail=1
	fi
done

if [ "$fail" != 0 ]; then
	exit 1
fi
echo "confidential-check: clean ($n commit messages in $range, and the tracked files)"
