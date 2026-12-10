// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed.boot;

import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.PropertySource;

/** The bootstrap variant: a @PropertySource of the application's own. */
@Configuration
@PropertySource("classpath:seed-extra.properties")
public class ExtraProperties {
}
