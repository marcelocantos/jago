// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.library;

import com.fasterxml.jackson.annotation.JsonIgnore;
import jakarta.persistence.*;
import java.util.*;
import org.hibernate.LazyInitializationException;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.http.HttpStatus;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;

@SpringBootApplication
public class Library {
    public static void main(String[] args) { SpringApplication.run(Library.class, args); }
}

@Entity
@Table(name = "releases")
class Album {
    @Id @Column(name = "catalog_no") Integer number;
    @Column(name = "category") String genre;
    @Column(name = "caption") String title;
    @ManyToMany(fetch = FetchType.LAZY)
    @JoinTable(name = "credits", joinColumns = @JoinColumn(name = "release_id"),
               inverseJoinColumns = @JoinColumn(name = "performer_id"))
    Set<Artist> musicians;
    public Integer getNumber() { return number; }
    public String getGenre() { return genre; }
    public String getTitle() { return title; }
    @JsonIgnore public Set<Artist> getMusicians() { return musicians; }
}

@Entity
@Table(name = "performers")
class Artist {
    @Id @Column(name = "artist_no") Integer code;
    @Column(name = "stage_name") String alias;
    public Integer getCode() { return code; }
    public String getAlias() { return alias; }
}

interface Artists extends JpaRepository<Artist,Integer> {}

interface Albums extends JpaRepository<Album, Integer> {
    @Transactional(readOnly = true)
    List<Album> findByGenreOrderByTitleDesc(String genre);

    @Query("select r from Album r where r.genre = :kind order by r.title asc")
    @Transactional(readOnly = true)
    List<Album> catalog(@org.springframework.data.repository.query.Param("kind") String value);

    @Query("select a from Album a")
    @Transactional(readOnly = true)
    List<Album> findByTitle(String title);
}

@RestController
class Catalog {
    private final Albums albums;
    private final Artists artists;
    Catalog(Albums albums, Artists artists) { this.albums = albums; this.artists = artists; }

    @GetMapping("/albums")
    public List<Album> all() { return albums.findAll(); }

    @GetMapping("/page")
    public Page<Album> page(@RequestParam("p") int page, @RequestParam("s") int size) {
        return albums.findAll(PageRequest.of(page, size));
    }

    @GetMapping("/album")
    public Album lookup(@RequestParam("n") Integer n) { return albums.findById(n).orElse(null); }

    @GetMapping("/filter")
    public List<Album> filter(@RequestParam(name = "g", required = false) String genre) {
        return albums.findByGenreOrderByTitleDesc(genre);
    }

    @GetMapping("/credits")
    @Transactional(readOnly = true)
    public int count(@RequestParam("n") Integer n) {
        return albums.findById(n).orElseThrow().getMusicians().size();
    }

    @GetMapping("/detached")
    public int detached(@RequestParam("n") Integer n) {
        return albums.findById(n).orElseThrow().getMusicians().size();
    }

    @ExceptionHandler(LazyInitializationException.class)
    @ResponseStatus(HttpStatus.CONFLICT)
    public Map<String,String> failure(LazyInitializationException error) {
        return Map.of("exception", error.getClass().getName(), "message", error.getMessage());
    }

    @GetMapping("/named")
    public List<Album> named(@RequestParam("v") String value) { return albums.catalog(value); }

    @GetMapping("/unsupported")
    public List<Album> declared(@RequestParam("t") String title) { return albums.findByTitle(title); }
}
