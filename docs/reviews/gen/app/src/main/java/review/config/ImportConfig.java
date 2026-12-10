// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Import;

@Configuration
@Import(StampRegistrar.class)
public class ImportConfig {
}
