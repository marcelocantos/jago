// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import java.util.concurrent.Callable;
import java.util.concurrent.CompletableFuture;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.context.request.async.DeferredResult;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;
import org.springframework.web.servlet.mvc.method.annotation.StreamingResponseBody;

/**
 * Handlers that return an asynchronous result. Spring answers after the
 * request thread returns; rt/web does not implement asynchronous
 * handling and refuses these methods by name.
 */
@RestController
@Profile("async")
@RequestMapping("/rv/async")
public class AsyncController {
    @GetMapping("/callable")
    public Callable<String> callable() { return () -> "callable"; }

    @GetMapping("/deferred")
    public DeferredResult<String> deferred() {
        DeferredResult<String> r = new DeferredResult<>();
        r.setResult("deferred");
        return r;
    }

    @GetMapping("/future")
    public CompletableFuture<String> future() { return CompletableFuture.completedFuture("future"); }

    @GetMapping("/stream")
    public StreamingResponseBody stream() { return out -> out.write("stream".getBytes()); }

    @GetMapping("/sse")
    public SseEmitter sse() {
        SseEmitter e = new SseEmitter();
        try {
            e.send("one");
        } catch (java.io.IOException ex) {
            throw new IllegalStateException(ex);
        }
        e.complete();
        return e;
    }

    @GetMapping("/plain")
    public String plain() { return "plain"; }
}
