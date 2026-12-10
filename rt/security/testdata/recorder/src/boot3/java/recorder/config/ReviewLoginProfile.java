// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder.config;

import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.Profile;

/** The second review's form-login chain (probe.ReviewLogin), as its LoginProfile imports it. */
@Configuration
@Profile("review-login")
@Import(probe.ReviewLogin.class)
public class ReviewLoginProfile {
}
