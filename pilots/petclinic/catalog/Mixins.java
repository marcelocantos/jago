// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.library;

import com.fasterxml.jackson.annotation.*;
import jakarta.persistence.*;
import java.util.List;
import org.springframework.boot.jackson.JacksonMixin;
import org.springframework.data.domain.Page;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.web.bind.annotation.*;

@MappedSuperclass
abstract class BaseMx {
    @Id Integer id;
    String tag;
    public Integer getId() { return id; }
    public String getTag() { return tag; }
}

@Entity
class AnnotatedRow extends BaseMx {}

@JacksonMixin(BaseMx.class)
@JsonInclude(JsonInclude.Include.NON_NULL)
abstract class BaseOverride {
    @JsonProperty("renamed_tag") public abstract String getTag();
}

@JacksonMixin(Page.class)
@JsonIgnoreProperties("pageable")
abstract class PageOverride {}

interface AnnotatedRows extends JpaRepository<AnnotatedRow,Integer> {}

@RestController
class MixingController {
    private final AnnotatedRows rows;
    MixingController(AnnotatedRows rows, Albums albums) { this.rows=rows; this.albums=albums; }

    @GetMapping("/unconstrained")
    public List<Album> unconstrained() { return albums.findAll(); }

    private final Albums albums;

    @GetMapping("/mixin-super")
    public List<AnnotatedRow> all() { return rows.findAll(); }
}
