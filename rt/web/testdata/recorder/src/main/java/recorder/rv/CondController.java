// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import org.springframework.context.annotation.Profile;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

/**
 * Conditional requests: a ResponseEntity with validators answered to every
 * method, so that the four preconditions (If-Match, If-Unmodified-Since,
 * If-None-Match, If-Modified-Since) can be crossed with GET, HEAD, PUT, POST,
 * DELETE and PATCH. The tag of "strong" holds a comma, which a split on
 * commas gets wrong.
 */
@RestController
@Profile("cond")
@RequestMapping("/rv/cond")
public class CondController {
    private static final String LM = "Wed, 01 Jan 2020 00:00:00 GMT";

    @RequestMapping(path = "/strong", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> strong() {
        return ResponseEntity.ok().eTag("\"rev,7\"").header("Last-Modified", LM).header("X-Other", "kept").body("edition");
    }

    @RequestMapping(path = "/weak", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> weak() {
        return ResponseEntity.ok().eTag("W/\"rev,7\"").header("Last-Modified", LM).body("edition");
    }

    @RequestMapping(path = "/etag", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> etag() {
        return ResponseEntity.ok().eTag("\"v1\"").body("edition");
    }

    @RequestMapping(path = "/lm", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> lm() {
        return ResponseEntity.ok().header("Last-Modified", LM).body("edition");
    }

    @RequestMapping(path = "/none", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> none() {
        return ResponseEntity.ok().body("edition");
    }

    @RequestMapping(path = "/bare", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> bare() {
        return ResponseEntity.ok().eTag("bare").header("Last-Modified", LM).body("edition");
    }

    @RequestMapping(path = "/badlm", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> badlm() {
        return ResponseEntity.ok().eTag("\"v1\"").header("Last-Modified", "garbage").body("edition");
    }

    @RequestMapping(path = "/obsolete", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> obsolete() {
        return ResponseEntity.ok().eTag("\"v1\"").header("Last-Modified", "Wednesday, 01-Jan-20 00:00:00 GMT").body("edition");
    }

    /** No body: an entity without one, to see what a 304 or 412 leaves. */
    @RequestMapping(path = "/empty", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<Void> empty() {
        return ResponseEntity.ok().eTag("\"v1\"").header("Last-Modified", LM).build();
    }

    /** The entity with a status other than 200: no precondition applies. */
    @RequestMapping(path = "/created", method = {RequestMethod.GET, RequestMethod.HEAD, RequestMethod.PUT,
            RequestMethod.POST, RequestMethod.DELETE, RequestMethod.PATCH})
    public ResponseEntity<String> created() {
        return ResponseEntity.status(201).eTag("\"v1\"").header("Last-Modified", LM).body("edition");
    }
}
