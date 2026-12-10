// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package audit;

import java.util.ArrayList;
import java.util.List;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.EnableAutoConfiguration;
import org.springframework.context.annotation.Configuration;
import org.springframework.jdbc.core.JdbcTemplate;

@Configuration(proxyBeanMethods = false)
@EnableAutoConfiguration
public class ConfigProbe {
    public static void main(String[] args) throws Exception {
        var properties = new ArrayList<>(List.of(args));
        String mode = System.getenv("R3_MODE");
        int wait = Integer.parseInt(System.getenv("R3_WAIT"));
        var app = new SpringApplication(ConfigProbe.class);
        try (var context = app.run(properties.toArray(String[]::new))) {
            var jdbc = context.getBean(JdbcTemplate.class);
            jdbc.execute("SET review.token = 'old'");
            if (mode.equals("pool-name")) {
                try (var held = jdbc.getDataSource().getConnection()) {
                    try {
                        jdbc.queryForObject("SELECT 41", Integer.class);
                        throw new IllegalStateException("expected exhausted pool");
                    } catch (org.springframework.jdbc.CannotGetJdbcConnectionException e) {
                        System.out.println("@@result " + e.getCause().getMessage().split(" - ", 2)[0]);
                        return;
                    }
                }
            }
            Thread.sleep(wait);
            String sql = switch (mode) {
                case "count" -> "SELECT count(*)::text FROM pg_stat_activity WHERE application_name = current_setting('application_name')";
                case "token" -> "SELECT coalesce(current_setting('review.token', true), 'new')";
                case "name" -> "SELECT current_setting('application_name')";
                default -> "SELECT (40 + 2)::text";
            };
            System.out.println("@@result " + jdbc.queryForObject(sql, String.class));
        }
    }
}
