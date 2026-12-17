// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.library;

import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;

abstract class BaseCtrl { final Albums data; BaseCtrl(Albums data) { this.data = data; } }

@RestController
class ChildCtrl extends BaseCtrl {
    ChildCtrl(Albums data) { super(data); }
    @GetMapping("/inherited") public java.util.List<Album> inherited() { return data.findAll(); }
}

@RestController
class OtherController {
    final Albums rows;
    org.hibernate.SessionFactory unsupported;
    OtherController(Albums rows) { this.rows=rows; }
    @GetMapping("/other") public java.util.List<Album> other() { return rows.findAll(); }
}

@jakarta.persistence.Entity
class Recording {
    @jakarta.persistence.Id Integer id;
    String genre;
    String title;
    public Integer getId() { return id; }
    public String getGenre() { return genre; }
    public String getTitle() { return title; }
}

interface Unmodelled extends JpaRepository<Recording,Integer> {
    @Query("select a from Recording a where a.genre = :v or a.title = :v")
    @Transactional(readOnly=true)
    java.util.List<Recording> disjunction(@Param("v") String value);

    @Query(value="select * from releases where category = :v",nativeQuery=true)
    @Transactional(readOnly=true)
    java.util.List<Recording> nativeRead(@Param("v") String value);
}

@RestController
class UnmodelledCtrl {
    final Unmodelled rows;
    UnmodelledCtrl(Unmodelled rows) { this.rows=rows; }
    @GetMapping("/disjunction")
    public java.util.List<Recording> either(@RequestParam("v") String v) { return rows.disjunction(v); }
    @GetMapping("/native")
    public java.util.List<Recording> raw(@RequestParam("v") String v) { return rows.nativeRead(v); }
}

@org.springframework.boot.jackson.JacksonComponent
class CustomPage extends tools.jackson.databind.ValueSerializer<org.springframework.data.domain.PageImpl<?>> {
    @Override
    public void serialize(org.springframework.data.domain.PageImpl<?> page, tools.jackson.core.JsonGenerator generator,
                          tools.jackson.databind.SerializationContext context) {
        generator.writeString("custom");
    }
}

@org.springframework.stereotype.Service
class Boundaries {
    final Albums rows;
    Boundaries(Albums rows) { this.rows=rows; }

    @Transactional
    public java.util.List<Album> write() { return rows.findAll(); }

    @org.springframework.cache.annotation.Cacheable("different")
    public java.util.List<Album> advised() { return rows.findAll(); }

    public int transformed() { return rows.findAll().size(); }

    public int select(Integer a, Integer b) { return 0; }
}

@RestController
class BoundaryController {
    final Boundaries service;
    BoundaryController(Boundaries service) { this.service=service; }
    @GetMapping("/write")
    public java.util.List<Album> write() { return service.write(); }
    @GetMapping("/advised")
    public java.util.List<Album> advised() { return service.advised(); }
    @GetMapping("/transformed")
    public int transformed() { return service.transformed(); }
    @GetMapping("/reversed")
    public int reversed(@RequestParam("a") Integer a, @RequestParam("b") Integer b) {
        return service.select(b,a);
    }
}
