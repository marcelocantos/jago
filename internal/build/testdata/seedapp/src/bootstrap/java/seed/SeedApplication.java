// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed;

import java.util.Map;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;

/** The bootstrap variant: main sets default properties before running. */
@SpringBootApplication
public class SeedApplication {
    public static void main(String[] args) {
        SpringApplication app = new SpringApplication(SeedApplication.class);
        app.setDefaultProperties(Map.of("seed.greeting", "FromDefaults"));
        app.run(args);
    }
}
