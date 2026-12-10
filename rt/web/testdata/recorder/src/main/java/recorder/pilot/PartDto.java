// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.pilot;

import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonTypeName;
import jakarta.validation.Valid;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;
import org.springframework.format.annotation.DateTimeFormat;

@JsonTypeName("Part")
public class PartDto {
    private String name;

    @recorder.pilot.AgeValidation
    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE)
    private LocalDate birthDate;

    private Integer id;

    private Integer thingId;

    private List<@Valid NoteDto> notes = new ArrayList<>();

    public PartDto() {
        super();
    }

    @NotNull @Pattern(regexp = "^[\\p{L}]+([ '-][\\p{L}]+){0,2}$") @Size(min = 1, max = 30)
    @JsonProperty("name")
    public String getName() {
        return name;
    }

    @JsonProperty("name")
    public void setName(String name) {
        this.name = name;
    }

    @NotNull @Valid
    @JsonProperty("birthDate")
    public LocalDate getBirthDate() {
        return birthDate;
    }

    @JsonProperty("birthDate")
    public void setBirthDate(LocalDate birthDate) {
        this.birthDate = birthDate;
    }

    @Min(value = 0)
    @JsonProperty("id")
    public Integer getId() {
        return id;
    }

    @JsonProperty("id")
    public void setId(Integer id) {
        this.id = id;
    }

    @Min(value = 0)
    @JsonProperty("thingId")
    public Integer getThingId() {
        return thingId;
    }

    @JsonProperty("thingId")
    public void setThingId(Integer thingId) {
        this.thingId = thingId;
    }

    @NotNull @Valid
    @JsonProperty("notes")
    public List<@Valid NoteDto> getNotes() {
        return notes;
    }

    @JsonProperty("notes")
    public void setNotes(List<@Valid NoteDto> notes) {
        this.notes = notes;
    }
}
