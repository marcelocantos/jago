// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonValue;

public enum Level {
    LOW(1), MID(5), HIGH(10);

    private final int code;

    Level(int code) { this.code = code; }

    @JsonValue
    public int getCode() { return code; }
}
