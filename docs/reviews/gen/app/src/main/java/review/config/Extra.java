// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.config;

/** Registered only by StampRegistrar, never by a stereotype or a @Bean method. */
public class Extra {
    public String value() {
        return "extra";
    }
}
