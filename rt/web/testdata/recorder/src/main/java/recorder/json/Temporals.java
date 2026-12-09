// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.time.ZonedDateTime;
import java.util.Date;
import java.util.UUID;

public class Temporals {
    private LocalDate date;
    private LocalDateTime dateTime;
    private LocalTime time;
    private Instant instant;
    private OffsetDateTime offset;
    private ZonedDateTime zoned;
    private Date legacy;
    private Duration duration;
    private UUID uuid;

    public LocalDate getDate() { return date; }
    public void setDate(LocalDate date) { this.date = date; }
    public LocalDateTime getDateTime() { return dateTime; }
    public void setDateTime(LocalDateTime dateTime) { this.dateTime = dateTime; }
    public LocalTime getTime() { return time; }
    public void setTime(LocalTime time) { this.time = time; }
    public Instant getInstant() { return instant; }
    public void setInstant(Instant instant) { this.instant = instant; }
    public OffsetDateTime getOffset() { return offset; }
    public void setOffset(OffsetDateTime offset) { this.offset = offset; }
    public ZonedDateTime getZoned() { return zoned; }
    public void setZoned(ZonedDateTime zoned) { this.zoned = zoned; }
    public Date getLegacy() { return legacy; }
    public void setLegacy(Date legacy) { this.legacy = legacy; }
    public Duration getDuration() { return duration; }
    public void setDuration(Duration duration) { this.duration = duration; }
    public UUID getUuid() { return uuid; }
    public void setUuid(UUID uuid) { this.uuid = uuid; }
}
