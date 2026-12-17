// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package sample.library;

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
