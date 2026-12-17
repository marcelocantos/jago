// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0


package sample.library;

import com.fasterxml.jackson.annotation.JsonIgnore;
import jakarta.persistence.*;
import java.util.*;
import java.util.stream.Collectors;
import org.springframework.cache.annotation.EnableCaching;
import org.springframework.cache.annotation.Cacheable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.web.bind.annotation.*;

@EnableCaching
@org.springframework.context.annotation.Configuration
class CacheConfig {}

@Entity @Table(name="vets")
class Practitioner {
    @Id Integer id;
    @Column(name="first_name") String given;
    @Column(name="last_name") String surname;
    @ManyToMany(fetch=FetchType.EAGER)
    @org.hibernate.annotations.BatchSize(size=16)
    @JoinTable(name="vet_specialties", joinColumns=@JoinColumn(name="vet_id"),
        inverseJoinColumns=@JoinColumn(name="specialty_id"))
    Set<Skill> skills;

    public Integer getId() { return id; }
    public String getGiven() { return given; }
    public String getSurname() { return surname; }
    @JsonIgnore public Set<Skill> getSkills() { return skills; }
    public List<Skill> getSorted() {
        return getSkills().stream().sorted(Comparator.comparing(Skill::getLabel)).collect(Collectors.toList());
    }
    public int getCount() { return getSkills().size(); }
}

@Entity @Table(name="specialties")
class Skill {
    @Id Integer id;
    @Column(name="name") String label;
    public Integer getId() { return id; }
    public String getLabel() { return label; }
}

interface Practitioners extends JpaRepository<Practitioner,Integer> {
    @Cacheable("all")
    List<Practitioner> findAll();
}

@jakarta.xml.bind.annotation.XmlRootElement
class Directory {
    private List<Practitioner> members;

    @jakarta.xml.bind.annotation.XmlElement
    public List<Practitioner> getMembers() {
        if (members == null) members = new ArrayList<>();
        return members;
    }
}

@RestController
class Roster {
    final Practitioners people;
    Roster(Practitioners people) { this.people=people; }
    @GetMapping(value="/roster", produces="application/json")
    public Directory list() {
        var result = new Directory();
        result.getMembers().addAll(people.findAll());
        return result;
    }
}
