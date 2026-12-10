# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
from pathlib import Path

from probe import BASE, BIN, JAVA_DIR, RAW, WORK, build, read, run, save, variant
from live import java, serve

here = Path(__file__).resolve().parent
omit = [JAVA_DIR + path for path in ["config/ImportConfig.java", "web/ExtraController.java",
        "config/ReviewConfig.java", "config/ShoutCondition.java", "web/NoticeController.java", "web/LoadController.java"]]
mvc = (WORK / "src-mvc/src/main/java/review/service/PingService.java").read_text()
edits = [(JAVA_DIR + "ReviewApplication.java", "SpringApplication.run(ReviewApplication.class, args);",
          "SpringApplication app = new SpringApplication(ReviewApplication.class);\n"
          "        app.addInitializers(new review.config.Initializer());\n        app.run(args);"),
         (JAVA_DIR + "config/HiddenConfig.java", '@Profile("hidden")',
          '@org.springframework.boot.autoconfigure.condition.ConditionalOnProperty(name="review.extension", havingValue="on")')]
m = variant("initializer", edits, omit, {JAVA_DIR + "service/PingService.java": mvc,
            JAVA_DIR + "config/Initializer.java": (here / "Initializer.java").read_text()})
build("initializer-build", m)
facts = WORK / "initializer-facts/default.json"
f = read(facts)
save(RAW / "initializer-witness.json", {k: f[k] for k in ("jar_sha256", "args", "config")} |
     {"selected_bean": f["beans"].get("hiddenToken"), "sources": f["property_sources"]})
serve("initializer-java", java(m["jar"]))
binary = WORK / "initializer-build/out/bin/review"
if binary.exists():
    serve("initializer-go", [binary])
    r = run([binary, "--jago.beans"], tag="initializer-beans")
    (RAW / "initializer-beans.txt").write_text(r.stdout + r.stderr)
    run([BIN, "wiringcheck", "-bin", binary, "-o", RAW / "initializer-wiring.json",
         WORK / "initializer-build/jago.yaml", facts], tag="initializer-wiring", check=False)
