// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonAlias;
import com.fasterxml.jackson.annotation.JsonProperty;

public enum Suit {
    @JsonProperty("H") HEARTS,
    @JsonProperty("S") @JsonAlias({"spade", "pik"}) SPADES,
    CLUBS;

    @Override
    public String toString() { return name().toLowerCase(); }
}
