// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pilot;

import java.time.LocalDate;

/** A bean shaped like the pilot service's Visit. */
public class Visit {
    private Integer id;
    private LocalDate date;
    private String description;

    public Integer getId() { return id; }
    public void setId(Integer id) { this.id = id; }
    public LocalDate getDate() { return date; }
    public void setDate(LocalDate date) { this.date = date; }
    public String getDescription() { return description; }
    public void setDescription(String description) { this.description = description; }
}
