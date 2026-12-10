// Review probe. Rewrites generated timestamps inside a Kafka record value.
// The seed instant 2026-01-01T00:00:00Z is left alone.
package jago.review;

import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import org.apache.kafka.clients.producer.ProducerInterceptor;
import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.clients.producer.RecordMetadata;

public final class ClockRewrite implements ProducerInterceptor<String, String> {
    static final Pattern INSTANT = Pattern.compile("\\d{4}-\\d{2}-\\d{2}T\\d{2}:\\d{2}:\\d{2}(?:\\.\\d+)?Z");
    static final String SEED = "2026-01-01T00:00:00Z";
    static final String FIXED = "2020-01-01T00:00:00Z";

    static String rewrite(String value) {
        if (value == null) {
            return null;
        }
        Matcher m = INSTANT.matcher(value);
        StringBuilder b = new StringBuilder();
        while (m.find()) {
            String found = m.group();
            m.appendReplacement(b, Matcher.quoteReplacement(SEED.equals(found) ? found : FIXED));
        }
        m.appendTail(b);
        return b.toString();
    }

    @Override
    public ProducerRecord<String, String> onSend(ProducerRecord<String, String> record) {
        String value = record.value();
        String rewritten = rewrite(value);
        if (rewritten != null && !rewritten.equals(value)) {
            System.err.println("jago-review: rewrote timestamps in the kafka value");
        }
        return new ProducerRecord<>(record.topic(), record.partition(), record.timestamp(), record.key(), rewritten,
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
