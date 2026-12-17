// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.library;

import com.fasterxml.jackson.annotation.JsonInclude;
import jakarta.persistence.*;
import java.util.List;
import java.lang.annotation.*;
import org.hibernate.annotations.ColumnTransformer;
import org.hibernate.annotations.Filter;
import org.hibernate.annotations.FilterDef;
import org.springframework.cache.annotation.Cacheable;
import org.springframework.cache.annotation.EnableCaching;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Lock;
import org.springframework.web.bind.annotation.*;

@interface Unknown {}
@Retention(RetentionPolicy.RUNTIME) @org.springframework.data.jpa.repository.EntityGraph(attributePaths="id") @interface WithGraph {}
@Retention(RetentionPolicy.RUNTIME) @Lock(LockModeType.PESSIMISTIC_READ) @interface ReadLock {}
@EnableCaching @org.springframework.context.annotation.Configuration class CacheConfig {}
class Hook { @PostLoad public void change(Listener value) {value.id=2;} }
@Converter(autoApply=true)
class Upper implements AttributeConverter<String,String> {
    public String convertToDatabaseColumn(String s) {return s;}
    public String convertToEntityAttribute(String s) {return s==null?null:s.toUpperCase();}
}

@Entity @EntityListeners(Hook.class)
class Listener {
    @Id Integer id;
    public Integer getId() { return id; }
}
interface ListenerRepo extends JpaRepository<Listener, Integer> {}
@RestController
class ListenerCtrl {
    final ListenerRepo rows;
    ListenerCtrl(ListenerRepo rows) { this.rows=rows; }
    @GetMapping("/listener")
    public List<Listener> read() { return rows.findAll(); }
}

@Entity
class Life {
    @Id Integer id;
    public Integer getId() { return id; }

    @PostLoad void load(){id=8;}
}
interface LifeRepo extends JpaRepository<Life, Integer> {}
@RestController
class LifeCtrl {
    final LifeRepo rows;
    LifeCtrl(LifeRepo rows) { this.rows=rows; }
    @GetMapping("/life")
    public List<Life> read() { return rows.findAll(); }
}

@Entity @JsonInclude(JsonInclude.Include.NON_NULL)
class Inclusion {
    @Id Integer id;
    public Integer getId() { return id; }
}
interface InclusionRepo extends JpaRepository<Inclusion, Integer> {}
@RestController
class InclusionCtrl {
    final InclusionRepo rows;
    InclusionCtrl(InclusionRepo rows) { this.rows=rows; }
    @GetMapping("/inclusion")
    public List<Inclusion> read() { return rows.findAll(); }
}

@Entity
class Converted {
    @Id Integer id;
    public Integer getId() { return id; }
    String text; public String getText(){return text;}
}
interface ConvertedRepo extends JpaRepository<Converted, Integer> {}
@RestController
class ConvertedCtrl {
    final ConvertedRepo rows;
    ConvertedCtrl(ConvertedRepo rows) { this.rows=rows; }
    @GetMapping("/converted")
    public List<Converted> read() { return rows.findAll(); }
}

@Entity
class Transform {
    @Id Integer id;
    public Integer getId() { return id; }
    @ColumnTransformer(read="upper(raw_txt)") @Column(name="raw_txt") String text; public String getText(){return text;}
}
interface TransformRepo extends JpaRepository<Transform, Integer> {}
@RestController
class TransformCtrl {
    final TransformRepo rows;
    TransformCtrl(TransformRepo rows) { this.rows=rows; }
    @GetMapping("/transform")
    public List<Transform> read() { return rows.findAll(); }
}

@Entity @FilterDef(name="activeOnly") @Filter(name="activeOnly",condition="id > 0")
class Scoped {
    @Id Integer id;
    public Integer getId() { return id; }
}
interface ScopedRepo extends JpaRepository<Scoped, Integer> {}
@RestController
class ScopedCtrl {
    final ScopedRepo rows;
    ScopedCtrl(ScopedRepo rows) { this.rows=rows; }
    @GetMapping("/scoped")
    public List<Scoped> read() { return rows.findAll(); }
}

@Entity @Unknown
class Novel {
    @Id Integer id;
    public Integer getId() { return id; }
}
interface NovelRepo extends JpaRepository<Novel, Integer> {}
@RestController
class NovelCtrl {
    final NovelRepo rows;
    NovelCtrl(NovelRepo rows) { this.rows=rows; }
    @GetMapping("/novel")
    public List<Novel> read() { return rows.findAll(); }
}

@Entity
class Graph {
    @Id Integer id;
    public Integer getId() { return id; }
}
interface GraphRepo extends JpaRepository<Graph, Integer> { @WithGraph List<Graph> findAll(); }
@RestController
class GraphCtrl {
    final GraphRepo rows;
    GraphCtrl(GraphRepo rows) { this.rows=rows; }
    @GetMapping("/graph")
    public List<Graph> read() { return rows.findAll(); }
}

@Entity
class Locked {
    @Id Integer id;
    public Integer getId() { return id; }
}
interface LockedRepo extends JpaRepository<Locked, Integer> { @ReadLock List<Locked> findAll(); }
@RestController
class LockedCtrl {
    final LockedRepo rows;
    LockedCtrl(LockedRepo rows) { this.rows=rows; }
    @GetMapping("/locked")
    public List<Locked> read() { return rows.findAll(); }
}

@Entity
class Cached {
    @Id Integer id;
    public Integer getId() { return id; }
}
interface CachedRepo extends JpaRepository<Cached, Integer> {}
@RestController
class CachedCtrl {
    final CachedRepo rows;
    CachedCtrl(CachedRepo rows) { this.rows=rows; }
    @GetMapping("/cached") @Cacheable("controller")
    public List<Cached> read() { return rows.findAll(); }
}
