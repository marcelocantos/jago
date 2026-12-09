// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonProperty;

public record Point(int x, int y, String label, @JsonProperty("z-index") Integer z) { }
