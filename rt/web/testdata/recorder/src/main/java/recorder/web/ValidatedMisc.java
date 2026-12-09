// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import jakarta.validation.constraints.AssertFalse;
import jakarta.validation.constraints.Future;
import jakarta.validation.constraints.FutureOrPresent;
import jakarta.validation.constraints.Negative;
import jakarta.validation.constraints.NegativeOrZero;
import jakarta.validation.constraints.NotEmpty;
import jakarta.validation.constraints.Null;
import jakarta.validation.constraints.Past;
import jakarta.validation.constraints.PastOrPresent;
import jakarta.validation.constraints.DecimalMin;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.Size;
import java.math.BigDecimal;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.Map;

/** The less common standard constraints, one field each. */
public class ValidatedMisc {
    @Negative
    public Integer negative;
    @NegativeOrZero
    public Double negativeOrZero;
    @Past
    public LocalDate past;
    @PastOrPresent
    public LocalDateTime pastOrPresent;
    @Future
    public Instant future;
    @FutureOrPresent
    public LocalDate futureOrPresent;
    @AssertFalse
    public Boolean mustBeFalse;
    @Null
    public String mustBeNull;
    @NotEmpty
    public Map<String, String> attributes;
    @Size(min = 1, max = 2)
    public Map<String, String> sized;
    @NotEmpty
    public String text;
    @DecimalMin(value = "10", inclusive = false)
    public BigDecimal above;
    @Min(5)
    public BigDecimal decimalMin;
    @Max(5)
    public Long longMax;
    @Size(min = 2)
    public String[] array;
}
