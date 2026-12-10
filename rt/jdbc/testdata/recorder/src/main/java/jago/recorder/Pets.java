// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

import org.springframework.data.jdbc.core.OneToManyResultSetExtractor;
import org.springframework.jdbc.core.RowMapper;

/**
 * The pilot service's entity classes and JDBC row mappers
 * (spring-petclinic-rest, model and repository.jdbc packages), with the
 * same properties, getters and setters and the same class hierarchy but
 * without the JPA annotations. toString prints the state, so that a
 * mapped object is recorded by value.
 */
public final class Pets {

    private Pets() {
    }

    public static class BaseEntity {
        protected Integer id;

        public Integer getId() {
            return id;
        }

        public void setId(Integer id) {
            this.id = id;
        }

        public boolean isNew() {
            return this.id == null;
        }
    }

    public static class NamedEntity extends BaseEntity {
        private String name;

        public String getName() {
            return this.name;
        }

        public void setName(String name) {
            this.name = name;
        }

        @Override
        public String toString() {
            return getClass().getSimpleName() + "(" + id + "," + name + ")";
        }
    }

    public static class Person extends BaseEntity {
        protected String firstName;
        protected String lastName;

        public String getFirstName() {
            return this.firstName;
        }

        public void setFirstName(String firstName) {
            this.firstName = firstName;
        }

        public String getLastName() {
            return this.lastName;
        }

        public void setLastName(String lastName) {
            this.lastName = lastName;
        }
    }

    public static class Owner extends Person {
        private String address;
        private String city;
        private String telephone;
        private Set<Pet> pets;

        public String getAddress() {
            return this.address;
        }

        public void setAddress(String address) {
            this.address = address;
        }

        public String getCity() {
            return this.city;
        }

        public void setCity(String city) {
            this.city = city;
        }

        public String getTelephone() {
            return this.telephone;
        }

        public void setTelephone(String telephone) {
            this.telephone = telephone;
        }

        protected Set<Pet> getPetsInternal() {
            if (this.pets == null) {
                this.pets = new HashSet<>();
            }
            return this.pets;
        }

        public List<Pet> getPets() {
            List<Pet> sortedPets = new ArrayList<>(getPetsInternal());
            sortedPets.sort(Comparator.comparing(Pet::getName, String.CASE_INSENSITIVE_ORDER));
            return Collections.unmodifiableList(sortedPets);
        }

        public void setPets(List<Pet> pets) {
            this.pets = new HashSet<>(pets);
        }

        public void addPet(Pet pet) {
            getPetsInternal().add(pet);
            pet.setOwner(this);
        }

        @Override
        public String toString() {
            return "Owner(" + id + "," + firstName + "," + lastName + "," + address + "," + city + "," + telephone
                    + ",pets=" + getPets() + ")";
        }
    }

    public static class PetType extends NamedEntity {
    }

    public static class Pet extends NamedEntity {
        private LocalDate birthDate;
        private PetType type;
        private Owner owner;
        private Set<Visit> visits;

        public LocalDate getBirthDate() {
            return this.birthDate;
        }

        public void setBirthDate(LocalDate birthDate) {
            this.birthDate = birthDate;
        }

        public PetType getType() {
            return this.type;
        }

        public void setType(PetType type) {
            this.type = type;
        }

        public Owner getOwner() {
            return this.owner;
        }

        public void setOwner(Owner owner) {
            this.owner = owner;
        }

        protected Set<Visit> getVisitsInternal() {
            if (this.visits == null) {
                this.visits = new HashSet<>();
            }
            return this.visits;
        }

        public List<Visit> getVisits() {
            List<Visit> sortedVisits = new ArrayList<>(getVisitsInternal());
            sortedVisits.sort(Comparator.comparing(Visit::getDate).reversed());
            return Collections.unmodifiableList(sortedVisits);
        }

        public void setVisits(List<Visit> visits) {
            this.visits = new HashSet<>(visits);
        }

        public void addVisit(Visit visit) {
            getVisitsInternal().add(visit);
            visit.setPet(this);
        }

        @Override
        public String toString() {
            return "Pet(" + id + "," + getName() + "," + birthDate + ",type=" + type + ",owner="
                    + (owner == null ? null : owner.getId()) + ",visits=" + getVisits() + ")";
        }
    }

    public static class Visit extends BaseEntity {
        private LocalDate date;
        private String description;
        private Pet pet;

        public LocalDate getDate() {
            return this.date;
        }

        public void setDate(LocalDate date) {
            this.date = date;
        }

        public String getDescription() {
            return this.description;
        }

        public void setDescription(String description) {
            this.description = description;
        }

        public Pet getPet() {
            return this.pet;
        }

        public void setPet(Pet pet) {
            this.pet = pet;
        }

        @Override
        public String toString() {
            return "Visit(" + id + "," + date + "," + description + ",pet=" + (pet == null ? null : pet.getId()) + ")";
        }
    }

    public static class JdbcPet extends Pet {
        private int typeId;
        private int ownerId;

        public int getTypeId() {
            return this.typeId;
        }

        public void setTypeId(int typeId) {
            this.typeId = typeId;
        }

        public int getOwnerId() {
            return this.ownerId;
        }

        public void setOwnerId(int ownerId) {
            this.ownerId = ownerId;
        }

        @Override
        public String toString() {
            return "JdbcPet(" + id + "," + getName() + "," + getBirthDate() + ",typeId=" + typeId + ",ownerId="
                    + ownerId + ",visits=" + getVisits() + ")";
        }
    }

    /** The pilot's JdbcPetRowMapper, also recording the row numbers it is given. */
    public static class JdbcPetRowMapper implements RowMapper<JdbcPet> {
        final List<Integer> rows = new ArrayList<>();

        @Override
        public JdbcPet mapRow(ResultSet rs, int rownum) throws SQLException {
            rows.add(rownum);
            JdbcPet pet = new JdbcPet();
            pet.setId(rs.getInt("pets_id"));
            pet.setName(rs.getString("name"));
            pet.setBirthDate(rs.getObject("birth_date", LocalDate.class));
            pet.setTypeId(rs.getInt("type_id"));
            pet.setOwnerId(rs.getInt("owner_id"));
            return pet;
        }
    }

    /** The pilot's JdbcVisitRowMapper, also recording the row numbers it is given. */
    public static class JdbcVisitRowMapper implements RowMapper<Visit> {
        final List<Integer> rows = new ArrayList<>();

        @Override
        public Visit mapRow(ResultSet rs, int row) throws SQLException {
            rows.add(row);
            Visit visit = new Visit();
            visit.setId(rs.getInt("visit_id"));
            visit.setDate(rs.getObject("visit_date", LocalDate.class));
            visit.setDescription(rs.getString("description"));
            return visit;
        }
    }

    /** The pilot's JdbcPetVisitExtractor. */
    public static class JdbcPetVisitExtractor extends OneToManyResultSetExtractor<JdbcPet, Visit, Integer> {

        public JdbcPetVisitExtractor() {
            super(new JdbcPetRowMapper(), new JdbcVisitRowMapper());
        }

        public JdbcPetVisitExtractor(JdbcPetRowMapper root, JdbcVisitRowMapper child, ExpectedResults expected) {
            super(root, child, expected);
        }

        @Override
        protected Integer mapPrimaryKey(ResultSet rs) throws SQLException {
            return rs.getInt("pets_id");
        }

        @Override
        protected Integer mapForeignKey(ResultSet rs) throws SQLException {
            if (rs.getObject("visits_pet_id") == null) {
                return null;
            } else {
                return rs.getInt("visits_pet_id");
            }
        }

        @Override
        protected void addChild(JdbcPet root, Visit child) {
            root.addVisit(child);
        }
    }

    /** A bean with primitive, boxed, enum and temporal properties, for row mapping. */
    public static class Gadget {
        private int id;
        private String name;
        private Integer qty;
        private java.math.BigDecimal price;
        private LocalDate made;
        private java.time.LocalDateTime madeAt;
        private boolean active;
        private double weight;
        private long big;
        private short small;
        private String code;
        private TypeScenarios.Colour colour;
        private String readOnlyNote = "ro";

        public int getId() {
            return id;
        }

        public void setId(int id) {
            this.id = id;
        }

        public String getName() {
            return name;
        }

        public void setName(String name) {
            this.name = name;
        }

        public Integer getQty() {
            return qty;
        }

        public void setQty(Integer qty) {
            this.qty = qty;
        }

        public java.math.BigDecimal getPrice() {
            return price;
        }

        public void setPrice(java.math.BigDecimal price) {
            this.price = price;
        }

        public LocalDate getMade() {
            return made;
        }

        public void setMade(LocalDate made) {
            this.made = made;
        }

        public java.time.LocalDateTime getMadeAt() {
            return madeAt;
        }

        public void setMadeAt(java.time.LocalDateTime madeAt) {
            this.madeAt = madeAt;
        }

        public boolean isActive() {
            return active;
        }

        public void setActive(boolean active) {
            this.active = active;
        }

        public double getWeight() {
            return weight;
        }

        public void setWeight(double weight) {
            this.weight = weight;
        }

        public long getBig() {
            return big;
        }

        public void setBig(long big) {
            this.big = big;
        }

        public short getSmall() {
            return small;
        }

        public void setSmall(short small) {
            this.small = small;
        }

        public String getCode() {
            return code;
        }

        public void setCode(String code) {
            this.code = code;
        }

        public TypeScenarios.Colour getColour() {
            return colour;
        }

        public void setColour(TypeScenarios.Colour colour) {
            this.colour = colour;
        }

        public String getReadOnlyNote() {
            return readOnlyNote;
        }

        @Override
        public String toString() {
            return "Gadget(" + id + "," + name + "," + qty + "," + price + "," + made + "," + madeAt + "," + active
                    + "," + weight + "," + big + "," + small + "," + code + "," + colour + ")";
        }
    }

    /** A class BeanPropertyRowMapper cannot instantiate: no default constructor. */
    public static class NoDefault {
        private final String name;

        public NoDefault(String name) {
            this.name = name;
        }

        public String getName() {
            return name;
        }
    }
}
