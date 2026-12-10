// Shared old-to-new UUID map for the JDBC wrapper and the Kafka interceptor.
package jago.review2;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;

final class UuidMap {
    static final UUID FIXED = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final ConcurrentHashMap<UUID, UUID> MAP = new ConcurrentHashMap<>();

    private UuidMap() {
    }

    static UUID rewrite(UUID id) {
        String defect = MutateDriver.DEFECT;
        if (!defect.startsWith("uuid-")) {
            return id;
        }
        if ("uuid-split".equals(defect)) {
            // The database keeps the original id. HTTP and Kafka do not.
            return id;
        }
        return MAP.computeIfAbsent(id, UuidMap::allocate);
    }

    static UUID lookupOrCreate(UUID id) {
        if ("uuid-fixed".equals(MutateDriver.DEFECT)) {
            remember(id, FIXED);
            return FIXED;
        }
        return MAP.computeIfAbsent(id, UuidMap::allocate);
    }

    private static UUID allocate(UUID id) {
        UUID next = "uuid-fixed".equals(MutateDriver.DEFECT) ? FIXED : UUID.randomUUID();
        remember(id, next);
        System.err.println("jago-review2: uuid " + id + " -> " + next);
        return next;
    }

    private static void remember(UUID id, UUID next) {
        String path = System.getenv("JAGO_REVIEW2_MAP");
        if (path == null || path.isEmpty()) {
            return;
        }
        String line = id + " " + next + "\n";
        try {
            Files.writeString(Path.of(path), line, StandardCharsets.UTF_8,
                    StandardOpenOption.CREATE, StandardOpenOption.APPEND);
        } catch (IOException e) {
            System.err.println("jago-review2: map write: " + e);
        }
    }
}
