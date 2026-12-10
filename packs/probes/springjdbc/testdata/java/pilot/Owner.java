// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pilot;

import java.util.ArrayList;
import java.util.List;

/** A bean shaped like the pilot service's Owner. */
public class Owner {
    private Integer id;
    private String firstName;
    private String lastName;
    private final List<JdbcPet> pets = new ArrayList<>();

    public Integer getId() { return id; }
    public void setId(Integer id) { this.id = id; }
    public boolean isNew() { return id == null; }
    public String getFirstName() { return firstName; }
    public void setFirstName(String firstName) { this.firstName = firstName; }
    public String getLastName() { return lastName; }
    public void setLastName(String lastName) { this.lastName = lastName; }
    public List<JdbcPet> getPets() { return pets; }
    public void addPet(JdbcPet pet) { pets.add(pet); }
}
