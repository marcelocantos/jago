// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import recorder.json.Computed;
import recorder.json.Cyc;
import recorder.json.Holder;
import recorder.json.Init;
import recorder.json.Tag;

/**
 * JSON written from object graphs that refer to themselves, from graphs
 * that are only deep, and beans read from a request body and written
 * back. The profile shows the exception's message in Boot's error body.
 */
@RestController
@Profile("rvjson")
@RequestMapping("/rv/json")
public class JsonController {
    @GetMapping("/cycle")
    public Cyc cycle() {
        Cyc n = new Cyc();
        n.setName("a");
        n.setSelf(n);
        return n;
    }

    @GetMapping("/two-cycle")
    public Cyc twoCycle() {
        Cyc a = new Cyc();
        Cyc b = new Cyc();
        a.setName("a");
        b.setName("b");
        a.setNext(b);
        b.setNext(a);
        return a;
    }

    @GetMapping("/map-cycle")
    public Map<String, Object> mapCycle() {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("k", 1);
        m.put("self", m);
        return m;
    }

    /**
     * The cyclic map behind a padding member: the bytes written before the
     * failure are the padding and the levels the depth limit allows. Tomcat
     * commits the response once more than its 8192-byte buffer has been
     * written, so the size of the padding decides whether the failure is
     * Boot's error response or a truncated 200.
     */
    @GetMapping("/pad-cycle")
    public Map<String, Object> padCycle(@RequestParam int pad) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("k", 1);
        m.put("self", m);
        Map<String, Object> outer = new LinkedHashMap<>();
        outer.put("pad", "x".repeat(pad));
        outer.put("m", m);
        return outer;
    }

    /** A bean with a long name that refers to itself: it fails after the name is written. */
    @GetMapping("/pad-self")
    public Cyc padSelf(@RequestParam int pad) {
        Cyc n = new Cyc();
        n.setName("x".repeat(pad));
        n.setSelf(n);
        return n;
    }

    /** A chain of n objects ending in null: finite, however deep. */
    @GetMapping("/chain")
    public Cyc chain(@RequestParam int n) {
        Cyc head = null;
        for (int i = n; i >= 1; i--) {
            Cyc c = new Cyc();
            c.setName("n" + i);
            c.setNext(head);
            head = c;
        }
        return head;
    }

    @PostMapping("/init")
    public Init init(@RequestBody Init body) { return body; }

    @PostMapping("/computed")
    public Computed computed(@RequestBody Computed body) { return body; }

    @PostMapping("/tag")
    public Tag tag(@RequestBody Tag body) { return body; }

    @PostMapping("/holder")
    public Holder holder(@RequestBody Holder body) { return body; }
}
