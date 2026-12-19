#!/bin/bash
# Records the fixtures of rt/view from a PetClinic jar (see the
# README.md of each fixture directory). Usage:
#
#	record.sh spring-petclinic.jar edge|notfound OUTDIR
#
# edge renders the templates and messages of testdata/edge inside the
# real application; notfound records the unmodified application's 404
# page in each language. The JVM started here is always stopped.
set -euo pipefail
jar=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
mode=$2
out=$(mkdir -p "$3" && cd "$3" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
java_home=${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}
work=$(mktemp -d "${TMPDIR:-/tmp}/view-record.XXXXXX")
pid=
trap 'test -z "$pid" || { kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null || true; }; rm -rf "$work"' EXIT

(cd "$work" && unzip -q "$jar")
if [ "$mode" = edge ]; then
	rm -rf "$work/BOOT-INF/classes/templates" "$work/BOOT-INF/classes/messages"
	cp -R "$here/edge/classpath/." "$work/BOOT-INF/classes/"
fi
main=$(tr -d '\r' <"$work/META-INF/MANIFEST.MF" | sed -n 's/^Start-Class: //p')
port=$((20000 + RANDOM % 20000))
(cd "$work" && exec "$java_home/bin/java" -Duser.language=en -Duser.country=AU \
	-cp "BOOT-INF/classes:BOOT-INF/lib/*" "$main" --server.port=$port \
	$([ "$mode" = edge ] && echo --spring.web.error.include-message=always --server.error.include-message=always)) >"$work/app.log" 2>&1 &
pid=$!
for _ in $(seq 600); do
	grep -q 'Started .* in ' "$work/app.log" && break
	kill -0 "$pid" 2>/dev/null || { tail -40 "$work/app.log" >&2; exit 1; }
	sleep 0.5
done
base=http://127.0.0.1:$port

# fetch NAME URL [curl options]: NAME.html is the body, NAME.hdr the
# headers with LF line ends.
fetch() {
	local name=$1 url=$2
	shift 2
	curl -sS --max-time 120 -H 'Accept: text/html' -D "$work/hdr" -o "$out/$name.html" "$@" "$base$url"
	tr -d '\r' <"$work/hdr" >"$out/$name.hdr"
}

case $mode in
edge)
	fetch page.en.next '/nosuch%26x%27y%22z%3Cw%3E'
	fetch welcome.en.next '/'
	# zh_TW goes before zh_TW_#Hant: the JDK's bundle cache answers
	# zh_TW differently once it has served zh_TW_#Hant.
	for l in zh_TW zh_TW_%23Hant zh_HK zh en_US xx; do
		name=${l/\%23/#}
		fetch "welcome.$name.first" "/?lang=$l"
	done
	# owners/ownerDetails.html with the model of a seeded owner: the
	# same one testdata/petclinic/views recorded for that request.
	fetch owner.1.first /owners/1
	fetch owner.6.first /owners/6
	# A template Thymeleaf itself rejects leaves a truncated page.
	if grep -m3 -A3 -E 'TemplateProcessingException|TemplateInputException' "$work/app.log" >&2; then
		echo "record.sh: a template failed on the JVM" >&2
		exit 1
	fi
	;;
notfound)
	for l in de en es fa hi ja ko pt ru tr xx; do
		rm -f "$work/jar.txt"
		fetch "notfound.$l.first" "/nosuch?lang=$l" -c "$work/jar.txt"
		fetch "notfound.$l.next" "/nosuch" -b "$work/jar.txt"
	done
	;;
*)
	echo "unknown mode $mode" >&2
	exit 2
	;;
esac
