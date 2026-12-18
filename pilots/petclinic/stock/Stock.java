// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.stock;

import jakarta.persistence.*;
import java.util.*;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.dao.OptimisticLockingFailureException;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;

// Writes through Spring Data JPA: persist with an identity key, merge of a
// detached entity, dirty checking, delete and deleteById, and Hibernate's
// flush order (updates before deletes) meeting a unique constraint.
@SpringBootApplication
public class Stock {
    public static void main(String[] args) { SpringApplication.run(Stock.class, args); }
}

@Entity
@Table(name="items")
class Item {
    @Id @GeneratedValue(strategy=GenerationType.IDENTITY) Integer id;
    String name;
    Long qty;

    public Integer getId() { return id; }
    public String getName() { return name; }
    public Long getQty() { return qty; }
    public void setId(Integer id) { this.id = id; }
    public void setName(String name) { this.name = name; }
    public void setQty(Long qty) { this.qty = qty; }
}

interface Items extends JpaRepository<Item,Integer> {}

@Service
@Transactional
class StockService {
    private final Items items;
    StockService(Items items) { this.items = items; }

    public Item create(String name, Long qty) {
        Item item = new Item();
        item.setName(name);
        item.setQty(qty);
        return items.save(item);
    }

    public Item rename(Integer id, String name) {
        Item item = items.findById(id).orElseThrow();
        item.setName(name);
        return item;
    }

    public Item replace(Integer id, String name, Long qty) {
        Item item = new Item();
        item.setId(id);
        item.setName(name);
        item.setQty(qty);
        return items.save(item);
    }

    public void remove(Integer id) { items.deleteById(id); }

    // Arithmetic on a loaded value: outside the write lane's program set.
    public Item restock(Integer id) {
        Item item = items.findById(id).orElseThrow();
        item.setQty(item.getQty() * 2);
        return item;
    }

    // A write that succeeds before a later step fails: only rollback undoes it.
    public Item copy(Integer from, String name) {
        Item item = new Item();
        item.setName(name);
        items.save(item);
        Item source = items.findById(from).orElseThrow();
        item.setQty(source.getQty());
        return item;
    }

    public Item absorb(Integer keep, Integer drop) {
        Item kept = items.findById(keep).orElseThrow();
        Item dropped = items.findById(drop).orElseThrow();
        items.delete(dropped);
        kept.setName(dropped.getName());
        return kept;
    }
}

@RestController
class StockController {
    private final StockService service;
    StockController(StockService service) { this.service = service; }

    @PostMapping("/items")
    public Item create(@RequestParam("name") String name, @RequestParam("qty") Long qty) {
        return service.create(name, qty);
    }

    @PatchMapping("/items/{id}")
    public Item rename(@PathVariable("id") Integer id, @RequestParam("name") String name) {
        return service.rename(id, name);
    }

    @PutMapping("/items/{id}")
    public Item replace(@PathVariable("id") Integer id, @RequestParam("name") String name, @RequestParam("qty") Long qty) {
        return service.replace(id, name, qty);
    }

    @DeleteMapping("/items/{id}")
    public void remove(@PathVariable("id") Integer id) { service.remove(id); }

    @PostMapping("/items/{id}/restock")
    public Item restock(@PathVariable("id") Integer id) { return service.restock(id); }

    @PostMapping("/items/{from}/copy")
    public Item copy(@PathVariable("from") Integer from, @RequestParam("name") String name) {
        return service.copy(from, name);
    }

    @PostMapping("/items/{keep}/absorb/{drop}")
    public Item absorb(@PathVariable("keep") Integer keep, @PathVariable("drop") Integer drop) {
        return service.absorb(keep, drop);
    }

    @ExceptionHandler(NoSuchElementException.class)
    @ResponseStatus(HttpStatus.NOT_FOUND)
    public void missing() {}

    @ExceptionHandler(DataIntegrityViolationException.class)
    @ResponseStatus(HttpStatus.CONFLICT)
    public void conflict() {}

    @ExceptionHandler(OptimisticLockingFailureException.class)
    @ResponseStatus(HttpStatus.GONE)
    public void stale() {}
}
