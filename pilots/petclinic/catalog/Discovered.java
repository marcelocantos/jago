// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.library;

import com.fasterxml.jackson.annotation.*;
import jakarta.persistence.*;
import java.util.List;
import org.springframework.beans.propertyeditors.StringTrimmerEditor;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.web.bind.WebDataBinder;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.method.annotation.MethodArgumentTypeMismatchException;

@RestController
class Trimmed {
    private final Albums rows;
    Trimmed(Albums rows) { this.rows=rows; }
    @InitBinder public void trim(WebDataBinder binder) {
        binder.registerCustomEditor(String.class,new StringTrimmerEditor(true));
    }
    @GetMapping("/trim") public List<Album> find(@RequestParam("q") String genre) {
        return rows.findByGenreOrderByTitleDesc(genre);
    }
}

abstract class Parent {
    @ModelAttribute public void stamp(jakarta.servlet.http.HttpServletResponse response) {
        response.addHeader("X-Model","parent");
    }
}

@RestController
class Child extends Parent {
    private final Albums rows;
    Child(Albums rows) { this.rows=rows; }
    @GetMapping("/parent") public List<Album> list() { return rows.findAll(); }
}

interface Mismatch {
    @ExceptionHandler(MethodArgumentTypeMismatchException.class)
    @ResponseStatus(org.springframework.http.HttpStatus.IM_USED)
    default void mismatch() {}
}

@RestController
class Implementor implements Mismatch {
    private final Albums rows;
    Implementor(Albums rows) { this.rows=rows; }
    @GetMapping("/interface") public Album get(@RequestParam("n") Integer n) {
        return rows.findById(n).orElse(null);
    }
}

@JsonIgnoreProperties("tag") interface IgnoreTag {}
@JsonInclude(JsonInclude.Include.NON_NULL) interface Sparse {}
@JsonPropertyOrder({"tag","id"}) interface Ordered {}

@MappedSuperclass
abstract class Entry {
    @Id Integer id;
    String tag;
    public Integer getId() { return id; }
    public String getTag() { return tag; }
}
@Entity class HiddenEntry extends Entry implements IgnoreTag {}
@Entity class SparseEntry extends Entry implements Sparse {}
@Entity class OrderedEntry extends Entry implements Ordered {}
@Entity class CustomEntry extends Entry {}

@Configuration(proxyBeanMethods=false)
class Overrides {
    @Bean org.springframework.boot.jackson.autoconfigure.JsonMapperBuilderCustomizer override() {
        return builder -> builder.withConfigOverride(CustomEntry.class,
            config -> config.setIgnorals(JsonIgnoreProperties.Value.forIgnoredProperties("tag")));
    }
}

interface HiddenRows extends JpaRepository<HiddenEntry,Integer> {}
interface SparseRows extends JpaRepository<SparseEntry,Integer> {}
interface OrderedRows extends JpaRepository<OrderedEntry,Integer> {}
interface CustomRows extends JpaRepository<CustomEntry,Integer> {}

@RestController
class Entries {
    private final HiddenRows hidden;
    private final SparseRows sparse;
    private final OrderedRows ordered;
    private final CustomRows custom;
    Entries(HiddenRows hidden,SparseRows sparse,OrderedRows ordered,CustomRows custom) {
        this.hidden=hidden; this.sparse=sparse; this.ordered=ordered; this.custom=custom;
    }
    @GetMapping("/hidden") public List<HiddenEntry> hidden() { return hidden.findAll(); }
    @GetMapping("/sparse") public List<SparseEntry> sparse() { return sparse.findAll(); }
    @GetMapping("/ordered") public List<OrderedEntry> ordered() { return ordered.findAll(); }
    @GetMapping("/overridden") public List<CustomEntry> custom() { return custom.findAll(); }
}
