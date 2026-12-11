// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.probe;

import java.util.Map;

import org.springframework.boot.Banner;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.ConfigurableApplicationContext;

/**
 * A Boot application whose only job is to start: spring-boot-starter-data-jpa
 * is on the class path, this entity makes Hibernate build a SessionFactory,
 * and the caller chooses the pool. It lives outside the recorder's
 * component scan, so the recorder's own start is not this one.
 */
@SpringBootApplication
public class ProviderProbe {

    public static ConfigurableApplicationContext start(Map<String, Object> props) {
        SpringApplication app = new SpringApplication(ProviderProbe.class);
        app.setDefaultProperties(props);
        app.setBannerMode(Banner.Mode.OFF);
        app.setLogStartupInfo(false);
        app.setRegisterShutdownHook(false);
        return app.run();
    }
}
