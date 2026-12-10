// Rewrites generated timestamps and UUIDs inside a Kafka record value,
// and can send the record to a topic the oracle is not reading.
package jago.review2;

import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.Map;
import java.util.UUID;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import org.apache.kafka.clients.producer.ProducerInterceptor;
import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.clients.producer.RecordMetadata;

public final class ValueRewrite implements ProducerInterceptor<String, String> {
    static final Pattern INSTANT = Pattern.compile("\\d{4}-\\d{2}-\\d{2}T\\d{2}:\\d{2}:\\d{2}(?:\\.\\d+)?Z");
    static final Pattern UUID_RE = Pattern.compile(
            "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}");
    static final String SEED = "2026-01-01T00:00:00Z";

    static String rewrite(String value) {
        if (value == null) {
            return null;
        }
        String defect = System.getProperty("jago.review2.defect", "");
        if (defect.startsWith("uuid-")) {
            Matcher m = UUID_RE.matcher(value);
            StringBuilder b = new StringBuilder();
            while (m.find()) {
                UUID id = UUID.fromString(m.group());
                UUID next = "uuid-split".equals(defect) ? UuidMap.lookupOrCreate(id) : UuidMap.rewrite(id);
                m.appendReplacement(b, Matcher.quoteReplacement(next.toString()));
            }
            m.appendTail(b);
            return b.toString();
        }
        Matcher m = INSTANT.matcher(value);
        StringBuilder b = new StringBuilder();
        boolean changed = false;
        while (m.find()) {
            String found = m.group();
            String next = found;
            if (!SEED.equals(found)) {
                next = switch (defect) {
                    case "plus1s" -> Instant.parse(found).plusSeconds(1).toString();
                    case "truncate-sec" -> Instant.parse(found).truncatedTo(ChronoUnit.SECONDS).toString();
                    default -> found;
                };
            }
            if (!next.equals(found)) {
                changed = true;
            }
            m.appendReplacement(b, Matcher.quoteReplacement(next));
        }
        m.appendTail(b);
        return changed ? b.toString() : value;
    }

    @Override
    public ProducerRecord<String, String> onSend(ProducerRecord<String, String> record) {
        String defect = System.getProperty("jago.review2.defect", "");
        String topic = record.topic();
        if ("drop-message".equals(defect)) {
            topic = "ledger.review-dropped";
            System.err.println("jago-review2: redirected a record off ledger.transfers");
        }
        String value = rewrite(record.value());
        if (value != null && !value.equals(record.value())) {
            System.err.println("jago-review2: rewrote the kafka value");
        }
        return new ProducerRecord<>(topic, record.partition(), record.timestamp(), record.key(), value,
                record.headers());
    }

    @Override
    public void onAcknowledgement(RecordMetadata metadata, Exception exception) {
    }

    @Override
    public void close() {
    }

    @Override
    public void configure(Map<String, ?> configs) {
    }
}
