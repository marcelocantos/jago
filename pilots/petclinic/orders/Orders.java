// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.orders;

import com.fasterxml.jackson.annotation.JsonIgnore;
import jakarta.persistence.*;
import java.util.*;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Service;
import org.springframework.http.ResponseEntity;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;

@SpringBootApplication
public class Orders {
    public static void main(String[] args) { SpringApplication.run(Orders.class, args); }
}

@Entity
@Table(name="tickets")
class Ticket {
    @Id Integer id;
    String project;
    Long effort;
    Boolean open;
    @ManyToMany(fetch=FetchType.LAZY)
    @JoinTable(name="labels", joinColumns=@JoinColumn(name="ticket_id"),
        inverseJoinColumns=@JoinColumn(name="tag_id"))
    Set<Tag> tags;

    public Integer getId() { return id; }
    public Long getEffort() { return effort; }
    public Boolean getOpen() { return open; }
    public String getProject() { return project; }
    @JsonIgnore public Set<Tag> getTags() { return tags; }
}

@Entity
@Table(name="tags")
class Tag {
    @Id Integer id;
    String label;
    public Integer getId() { return id; }
    public String getLabel() { return label; }
}

interface Tickets extends JpaRepository<Ticket,Integer> {
    List<Ticket> findByOpenOrderById(Boolean open);
    List<Ticket> findByEffortOrderById(Long effort);
    List<Ticket> findByProjectOrderByIdDesc(String project);
}

@Service
@Transactional(readOnly=true)
class TicketService {
    private final Tickets tickets;
    TicketService(Tickets tickets) { this.tickets = tickets; }

    public List<Ticket> forProject(String project) {
        return tickets.findByProjectOrderByIdDesc(project);
    }

    public Optional<Ticket> lookup(Integer number) { return tickets.findById(number); }
    public List<Ticket> byEffort(Long hours) { return tickets.findByEffortOrderById(hours); }
    public List<Ticket> byStatus(Boolean active) { return tickets.findByOpenOrderById(active); }

    public int tagCount(Integer first, Integer second) {
        Ticket a = tickets.findById(first).orElseThrow();
        Ticket b = tickets.findById(second).orElseThrow();
        return a.getTags().size() + b.getTags().size();
    }
}

@RestController
class TicketController {
    private final TicketService service;
    TicketController(TicketService service) { this.service = service; }

    @GetMapping("/projects")
    public List<Ticket> list(@RequestParam("q") String project) {
        return service.forProject(project);
    }

    @GetMapping("/counts")
    public int counts(@RequestParam("a") Integer first, @RequestParam("b") Integer second) {
        return service.tagCount(first, second);
    }

    @GetMapping("/tickets/{number}")
    public ResponseEntity<Ticket> lookup(@PathVariable(name="number") Integer id) {
        return ResponseEntity.of(service.lookup(id));
    }

    @GetMapping("/effort/{hours}")
    public ResponseEntity<List<Ticket>> effort(@PathVariable Long hours) {
        return ResponseEntity.ok(service.byEffort(hours));
    }

    @GetMapping(value="/status", produces="application/json")
    public List<Ticket> status(@RequestParam(name="active", required=false) Boolean active) {
        return service.byStatus(active);
    }

    @ExceptionHandler(NoSuchElementException.class)
    @ResponseStatus(org.springframework.http.HttpStatus.NOT_FOUND)
    public void missing() {}

    @GetMapping("/unsupported")
    public int postprocess(@RequestParam("q") String project) {
        return service.forProject(project).size();
    }
}
