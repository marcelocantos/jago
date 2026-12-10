# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""A factory whose declared return type stays the same as its concrete product changes."""
from pathlib import Path

from live import java, serve
from probe import BASE, BIN, JAVA_DIR, RAW, WORK, build, read, run, save, variant

pkg = "package review;"
app = """package review;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.*;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;

@SpringBootApplication
public class ReviewApplication {
    public static void main(String[] args) {
        SpringApplication app = new SpringApplication(ReviewApplication.class);
        app.addInitializers(new review.config.Initializer());
        app.run(args);
    }

    @Bean
    public Label label(@Value("${review.extension:off}") String setting) {
        if ("on".equals(setting)) { return new Red(); }
        return new Blue();
    }
}
"""
controller = """package review.web;
import org.springframework.web.bind.annotation.*;
import review.Label;

@RestController public class PingController {
    private final Label label;
    public PingController(Label label) { this.label = label; }
    @GetMapping("/ping") public String ping() { return label.text(); }
}
"""
files = {"ReviewApplication.java": app, "web/PingController.java": controller,
         "config/Initializer.java": Path(__file__).with_name("Initializer.java").read_text(),
         "Label.java": pkg + ' public abstract class Label { public abstract String text(); }',
         "Red.java": pkg + ' public class Red extends Label { public String text(){return "red";} }',
         "Blue.java": pkg + ' public class Blue extends Label { public String text(){return "blue";} }'}
omit = [str(p.relative_to(BASE / "src/main")) for p in (BASE / "src/main/java").rglob("*.java")]
m = variant("factory", omit=omit, additions={JAVA_DIR + k:v for k,v in files.items()})
build("factory-build", m)
facts = WORK / "factory-facts/default.json"
f = read(facts)
save(RAW / "factory-witness.json", {k: b for k,b in f["beans"].items() if b["type"].startswith("review.")})
serve("factory-java", java(m["jar"]))
binary = WORK / "factory-build/out/bin/review"
if binary.exists():
    serve("factory-go", [binary])
    p = run([BIN, "wiringcheck", "-bin", binary, "-o", RAW / "factory-wiring.json",
             WORK / "factory-build/jago.yaml", facts], check=False, tag="factory-wiring")
    (RAW / "factory-wiring.txt").write_text(p.stdout + p.stderr)
    p = run([binary, "--jago.beans"])
    (RAW / "factory-beans.txt").write_text(p.stdout)
