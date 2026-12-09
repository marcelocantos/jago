// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonCreator;
import com.fasterxml.jackson.annotation.JsonProperty;
import java.math.BigDecimal;

/** Immutable, built through an annotated constructor. */
public class Money {
    private final BigDecimal amount;
    private final String currency;
    private final int minorUnits;
    private String memo;

    @JsonCreator
    public Money(@JsonProperty(value = "amount", required = true) BigDecimal amount,
            @JsonProperty("currency") String currency,
            @JsonProperty("minorUnits") int minorUnits) {
        this.amount = amount;
        this.currency = currency == null ? "XXX" : currency;
        this.minorUnits = minorUnits;
    }

    public BigDecimal getAmount() { return amount; }
    public String getCurrency() { return currency; }
    public int getMinorUnits() { return minorUnits; }
    public String getMemo() { return memo; }
    public void setMemo(String memo) { this.memo = memo; }
}
