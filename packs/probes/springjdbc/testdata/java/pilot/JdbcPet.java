// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pilot;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

/** A bean shaped like the pilot service's JdbcPet. */
public class JdbcPet {
    private Integer id;
    private String name;
    private LocalDate birthDate;
    private int typeId;
    private int ownerId;
    private final List<Visit> visits = new ArrayList<>();

    public Integer getId() { return id; }
    public void setId(Integer id) { this.id = id; }
    public String getName() { return name; }
    public void setName(String name) { this.name = name; }
    public LocalDate getBirthDate() { return birthDate; }
    public void setBirthDate(LocalDate birthDate) { this.birthDate = birthDate; }
    public int getTypeId() { return typeId; }
    public void setTypeId(int typeId) { this.typeId = typeId; }
    public int getOwnerId() { return ownerId; }
    public void setOwnerId(int ownerId) { this.ownerId = ownerId; }
    public List<Visit> getVisits() { return visits; }
    public void addVisit(Visit visit) { visits.add(visit); }
}
