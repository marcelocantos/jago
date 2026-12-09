// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import com.fasterxml.jackson.annotation.JsonFormat;
import java.math.BigDecimal;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.util.Date;

/** @JsonFormat at the property. */
public class Formats {
    @JsonFormat(pattern = "dd/MM/yyyy")
    public LocalDate slashDate;
    @JsonFormat(pattern = "yyyy-MM-dd HH:mm:ss")
    public LocalDateTime spaceDateTime;
    @JsonFormat(pattern = "HH:mm")
    public LocalTime shortTime;
    @JsonFormat(pattern = "yyyy-MM-dd'T'HH:mm:ss.SSSXXX")
    public OffsetDateTime millisOffset;
    @JsonFormat(shape = JsonFormat.Shape.STRING, pattern = "yyyy-MM-dd")
    public Date legacyDay;
    @JsonFormat(pattern = "yyyy-MM-dd HH:mm", timezone = "Asia/Tokyo")
    public Date legacyTokyo;
    @JsonFormat(shape = JsonFormat.Shape.NUMBER)
    public Instant numericInstant;
    @JsonFormat(shape = JsonFormat.Shape.STRING)
    public int stringInt;
    @JsonFormat(shape = JsonFormat.Shape.STRING)
    public BigDecimal stringDecimal;
    @JsonFormat(shape = JsonFormat.Shape.NUMBER)
    public LocalDate numericDate;
    @JsonFormat(shape = JsonFormat.Shape.STRING, timezone = "UTC")
    public Instant utcInstant;
}
