// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Path variables whose names are not the Java parameter's, or are not
 * valid Java identifiers (a hyphen is allowed: {item-id}). A name Spring
 * refuses ({a.b}, {2y}) stops the application starting, so it cannot be
 * recorded here; testdata/pathvars records the pattern parser itself.
 */
@RestController
@Profile("rvbind")
@RequestMapping("/rv/bind")
public class PathNameController {
    @GetMapping("/hyphen/{item-id}")
    public String hyphen(@PathVariable("item-id") String id) { return "hyphen:" + id; }

    @GetMapping("/underscore/{item_id}")
    public String underscore(@PathVariable("item_id") String id) { return "underscore:" + id; }

    @GetMapping("/camel/{itemId}")
    public String camel(@PathVariable String itemId) { return "camel:" + itemId; }

    @GetMapping("/upper/{ItemID}")
    public String upper(@PathVariable("ItemID") String id) { return "upper:" + id; }

    @GetMapping("/unicode/{naïve}")
    public String unicode(@PathVariable("naïve") String v) { return "unicode:" + v; }

    @GetMapping("/regex/{item-id:\\d+}")
    public int regex(@PathVariable("item-id") int id) { return id + 1; }

    @GetMapping("/two/{first-name}/{last-name}")
    public String two(@PathVariable("first-name") String first, @PathVariable("last-name") String last) { return first + " " + last; }

    @GetMapping("/mismatch/{item-id}")
    public String mismatch(@PathVariable String itemId) { return "mismatch:" + itemId; }

    @GetMapping("/mismatch-name/{item-id}")
    public String mismatchName(@PathVariable("itemId") String id) { return "mismatch-name:" + id; }

    @GetMapping("/star/{*rest-of}")
    public String star(@PathVariable("rest-of") String rest) { return "star:" + rest; }

    @GetMapping("/dollar/{a$b}")
    public String dollar(@PathVariable("a$b") String v) { return "dollar:" + v; }
}
