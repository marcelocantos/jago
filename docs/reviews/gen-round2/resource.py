# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
from live import java, serve
from probe import BASE, BASE_MANIFEST, JAR, NOTICE, RAW, WORK, build, decision, qs, read, variant

q = qs(read(RAW / "original-open.json")["plan"])[NOTICE]
ds = [decision(q)]
build("resource-before", BASE_MANIFEST, ds)
m = variant("messages-only", additions={"resources/messages.properties": "review.notice=from-new-bundle\n"})
build("resource-after", m, ds)
serve("resource-before", java(JAR), paths=["/notice"])
serve("resource-after", java(m["jar"]), paths=["/notice"])
