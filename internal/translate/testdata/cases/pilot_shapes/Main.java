package cases.pilot_shapes;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.Comparator;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.stream.Collectors;

/** The shapes of a small layered service: entities, DTOs, a mapper. */
public class Main {
    static class BaseEntity {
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

    static class NamedEntity extends BaseEntity {
        private String name;

        public String getName() {
            return this.name;
        }

        public void setName(String name) {
            this.name = name;
        }

        @Override
        public String toString() {
            return this.getName();
        }
    }

    static class Person extends BaseEntity {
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

    static class PetType extends NamedEntity {
    }

    static class Visit extends BaseEntity {
        private LocalDate date;
        private String description;
        private Pet pet;

        public Visit() {
            this.date = LocalDate.of(2024, 2, 29);
        }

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
    }

    static class Pet extends NamedEntity {
        private LocalDate birthDate;
        private PetType type;
        private Owner owner;
        private Set<Visit> visits;

        public void setBirthDate(LocalDate birthDate) {
            this.birthDate = birthDate;
        }

        public LocalDate getBirthDate() {
            return this.birthDate;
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
            sortedVisits.sort(Comparator.comparing(Visit::getDate).reversed().thenComparing(Visit::getDescription));
            return Collections.unmodifiableList(sortedVisits);
        }

        public void addVisit(Visit visit) {
            getVisitsInternal().add(visit);
            visit.setPet(this);
        }
    }

    static class Owner extends Person {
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

        public Pet getPet(String name) {
            return getPet(name, false);
        }

        public Pet getPet(String name, boolean ignoreNew) {
            name = name.toLowerCase();
            for (Pet pet : getPetsInternal()) {
                if (!ignoreNew || !pet.isNew()) {
                    String compName = pet.getName();
                    compName = compName.toLowerCase();
                    if (compName.equals(name)) {
                        return pet;
                    }
                }
            }
            return null;
        }

        @Override
        public String toString() {
            return "Owner[id=" + this.getId() + ", new=" + this.isNew() + ", lastName=" + this.getLastName() + ", firstName=" + this.getFirstName() + ", address=" + this.address + ", city=" + this.city + ", telephone=" + this.telephone + "]";
        }
    }

    // DTOs in the style of an OpenAPI generator.
    static class PetDto {
        private String name;
        private LocalDate birthDate;
        private Integer id;
        private Integer ownerId;
        private List<VisitDto> visits = new ArrayList<>();

        public PetDto name(String name) {
            this.name = name;
            return this;
        }

        public String getName() {
            return name;
        }

        public void setName(String name) {
            this.name = name;
        }

        public PetDto birthDate(LocalDate birthDate) {
            this.birthDate = birthDate;
            return this;
        }

        public LocalDate getBirthDate() {
            return birthDate;
        }

        public void setBirthDate(LocalDate birthDate) {
            this.birthDate = birthDate;
        }

        public PetDto id(Integer id) {
            this.id = id;
            return this;
        }

        public Integer getId() {
            return id;
        }

        public void setId(Integer id) {
            this.id = id;
        }

        public Integer getOwnerId() {
            return ownerId;
        }

        public void setOwnerId(Integer ownerId) {
            this.ownerId = ownerId;
        }

        public PetDto addVisitsItem(VisitDto visitsItem) {
            if (this.visits == null) {
                this.visits = new ArrayList<>();
            }
            this.visits.add(visitsItem);
            return this;
        }

        public List<VisitDto> getVisits() {
            return visits;
        }

        public void setVisits(List<VisitDto> visits) {
            this.visits = visits;
        }

        @Override
        public boolean equals(Object o) {
            if (this == o) {
                return true;
            }
            if (o == null || getClass() != o.getClass()) {
                return false;
            }
            PetDto pet = (PetDto) o;
            return Objects.equals(this.name, pet.name) && Objects.equals(this.birthDate, pet.birthDate) && Objects.equals(this.id, pet.id) && Objects.equals(this.ownerId, pet.ownerId) && Objects.equals(this.visits, pet.visits);
        }

        @Override
        public int hashCode() {
            return Objects.hash(name, birthDate, id, ownerId, visits);
        }

        @Override
        public String toString() {
            StringBuilder sb = new StringBuilder();
            sb.append("class PetDto {\n");
            sb.append("    name: ").append(toIndentedString(name)).append("\n");
            sb.append("    birthDate: ").append(toIndentedString(birthDate)).append("\n");
            sb.append("    id: ").append(toIndentedString(id)).append("\n");
            sb.append("    ownerId: ").append(toIndentedString(ownerId)).append("\n");
            sb.append("    visits: ").append(toIndentedString(visits)).append("\n");
            sb.append("}");
            return sb.toString();
        }

        private String toIndentedString(Object o) {
            if (o == null) {
                return "null";
            }
            return o.toString().replace("\n", "\n    ");
        }
    }

    static class VisitDto {
        private LocalDate date;
        private String description;
        private Integer id;

        public VisitDto date(LocalDate date) {
            this.date = date;
            return this;
        }

        public LocalDate getDate() {
            return date;
        }

        public void setDate(LocalDate date) {
            this.date = date;
        }

        public String getDescription() {
            return description;
        }

        public void setDescription(String description) {
            this.description = description;
        }

        public Integer getId() {
            return id;
        }

        public void setId(Integer id) {
            this.id = id;
        }

        @Override
        public boolean equals(Object o) {
            if (this == o) {
                return true;
            }
            if (o == null || getClass() != o.getClass()) {
                return false;
            }
            VisitDto visit = (VisitDto) o;
            return Objects.equals(this.date, visit.date) && Objects.equals(this.description, visit.description) && Objects.equals(this.id, visit.id);
        }

        @Override
        public int hashCode() {
            return Objects.hash(date, description, id);
        }

        @Override
        public String toString() {
            StringBuilder sb = new StringBuilder();
            sb.append("class VisitDto {\n");
            sb.append("    date: ").append(date).append("\n");
            sb.append("    description: ").append(description).append("\n");
            sb.append("    id: ").append(id).append("\n");
            sb.append("}");
            return sb.toString();
        }
    }

    // A mapper in the style MapStruct generates.
    interface PetMapper {
        PetDto toPetDto(Pet pet);

        Collection<PetDto> toPetsDto(Collection<Pet> pets);

        Pet toPet(PetDto petDto);
    }

    static class PetMapperImpl implements PetMapper {
        @Override
        public PetDto toPetDto(Pet pet) {
            if (pet == null) {
                return null;
            }
            PetDto petDto = new PetDto();
            petDto.setOwnerId(petOwnerId(pet));
            petDto.setName(pet.getName());
            petDto.setBirthDate(pet.getBirthDate());
            petDto.setId(pet.getId());
            petDto.setVisits(visitListToVisitDtoList(pet.getVisits()));
            return petDto;
        }

        @Override
        public Collection<PetDto> toPetsDto(Collection<Pet> pets) {
            if (pets == null) {
                return null;
            }
            Collection<PetDto> collection = new ArrayList<PetDto>(pets.size());
            for (Pet pet : pets) {
                collection.add(toPetDto(pet));
            }
            return collection;
        }

        @Override
        public Pet toPet(PetDto petDto) {
            if (petDto == null) {
                return null;
            }
            Pet pet = new Pet();
            pet.setId(petDto.getId());
            pet.setName(petDto.getName());
            pet.setBirthDate(petDto.getBirthDate());
            return pet;
        }

        private Integer petOwnerId(Pet pet) {
            Owner owner = pet.getOwner();
            if (owner == null) {
                return null;
            }
            return owner.getId();
        }

        protected VisitDto visitToVisitDto(Visit visit) {
            if (visit == null) {
                return null;
            }
            VisitDto visitDto = new VisitDto();
            visitDto.setDate(visit.getDate());
            visitDto.setDescription(visit.getDescription());
            visitDto.setId(visit.getId());
            return visitDto;
        }

        protected List<VisitDto> visitListToVisitDtoList(List<Visit> list) {
            if (list == null) {
                return null;
            }
            List<VisitDto> list1 = new ArrayList<VisitDto>(list.size());
            for (Visit visit : list) {
                list1.add(visitToVisitDto(visit));
            }
            return list1;
        }

        protected Set<String> names(Collection<Pet> pets) {
            Set<String> set = new LinkedHashSet<String>(Math.max((int) (pets.size() / .75f) + 1, 16));
            for (Pet pet : pets) {
                set.add(pet.getName());
            }
            return set;
        }
    }

    static class NotFound extends RuntimeException {
        private final String kind;

        NotFound(String kind, Object id) {
            super(String.format("%s with id %s not found", kind, id));
            this.kind = kind;
        }

        String kind() {
            return kind;
        }
    }

    static final class Roles {
        static final String OWNER_ADMIN = "ROLE_OWNER_ADMIN";
        static final String VET_ADMIN = "ROLE_VET_ADMIN";
        static final List<String> ALL = List.of(OWNER_ADMIN, VET_ADMIN);

        private Roles() {
        }
    }

    static String status(String role) {
        switch (role) {
            case Roles.OWNER_ADMIN:
                return "owners";
            case Roles.VET_ADMIN:
                return "vets";
            default:
                return String.format("unknown(%s)", role);
        }
    }

    static Optional<Owner> find(List<Owner> owners, int id) {
        return owners.stream().filter(o -> o.getId() != null && o.getId() == id).findFirst();
    }

    static Owner owner(Integer id, String first, String last) {
        Owner o = new Owner();
        o.setId(id);
        o.setFirstName(first);
        o.setLastName(last);
        o.setAddress("110 W. Liberty St.");
        o.setCity("Madison");
        o.setTelephone("6085551023");
        return o;
    }

    static Pet pet(Integer id, String name, LocalDate born) {
        Pet p = new Pet();
        p.setId(id);
        p.setName(name);
        p.setBirthDate(born);
        return p;
    }

    public static void main(String[] args) {
        Owner george = owner(1, "George", "Franklin");
        Owner unsaved = owner(null, "Betty", "Davis");
        Pet leo = pet(1, "Leo", LocalDate.of(2010, 9, 7));
        Pet basil = pet(2, "basil", LocalDate.of(2012, 8, 6));
        Pet rosy = pet(null, "Rosy", LocalDate.of(2011, 4, 17));
        george.addPet(leo);
        george.addPet(rosy);
        george.addPet(basil);
        for (int i = 0; i < 3; i++) {
            Visit v = new Visit();
            v.setId(10 + i);
            v.setDescription(i == 1 ? "rabies shot" : "checkup " + i);
            v.setDate(LocalDate.of(2013, 1, 1 + (i % 2)));
            leo.addVisit(v);
        }
        System.out.println(george + " " + unsaved.isNew() + " " + george.getPets() + " " + george.getPet("LEO") + " " + george.getPet("rosy", true) + " " + george.getPet("nobody"));
        try {
            george.getPets().add(rosy);
        } catch (UnsupportedOperationException e) {
            System.out.println("pets are read-only");
        }

        PetMapperImpl mapper = new PetMapperImpl();
        PetDto dto = mapper.toPetDto(leo);
        System.out.println(dto);
        System.out.println(mapper.toPetDto(null) + " " + mapper.toPetsDto(null) + " " + mapper.toPet(null) + " " + mapper.names(george.getPets()));
        Collection<PetDto> dtos = mapper.toPetsDto(george.getPets());
        System.out.println(dtos.size() + " " + dtos.stream().map(PetDto::getName).collect(Collectors.joining(",")) + " " + dtos.stream().map(PetDto::getOwnerId).collect(Collectors.toList()));
        PetDto same = mapper.toPetDto(leo);
        PetDto other = new PetDto().name("Leo").id(1).birthDate(LocalDate.of(2010, 9, 7));
        System.out.println(dto.equals(same) + " " + (dto.hashCode() == same.hashCode()) + " " + dto.equals(other) + " " + dto.equals(null) + " " + dto.equals("Leo") + " " + other.addVisitsItem(new VisitDto().date(LocalDate.of(2020, 1, 2))).getVisits().size() + " " + new VisitDto().hashCode() + " " + new PetDto().hashCode() + " " + other.hashCode());
        Pet back = mapper.toPet(dto);
        System.out.println(back + " " + back.getId() + " " + back.getBirthDate() + " " + back.getOwner() + " " + back.getVisits());

        List<Owner> owners = List.of(george, unsaved);
        System.out.println(find(owners, 1).map(Owner::getLastName).orElse("?") + " " + find(owners, 5).isPresent() + " " + owners.stream().filter(BaseEntity::isNew).map(Person::getFirstName).collect(Collectors.toList()));
        try {
            Owner missing = find(owners, 42).orElseThrow(() -> new NotFound("Owner", 42));
            System.out.println(missing);
        } catch (NotFound e) {
            System.out.println(e.getMessage() + " [" + e.kind() + "]");
        }
        System.out.println(status(Roles.OWNER_ADMIN) + " " + status("ROLE_VET_ADMIN") + " " + status("x") + " " + Roles.ALL);
        PetType cat = new PetType();
        cat.setName("cat");
        leo.setType(cat);
        NamedEntity named = leo.getType();
        BaseEntity baseEntity = named;
        System.out.println(named + " " + baseEntity.isNew() + " " + (baseEntity instanceof PetType) + " " + String.valueOf(leo.getType()) + " " + leo.getOwner().getPets().indexOf(leo));
    }
}
