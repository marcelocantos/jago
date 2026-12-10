// Review probe. Publishes the same record on the same partition under another key.
package jago.review;

import java.nio.charset.StandardCharsets;
import java.util.Map;

import org.apache.kafka.clients.producer.ProducerInterceptor;
import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.clients.producer.RecordMetadata;

public final class KeySwap implements ProducerInterceptor<String, String> {
    static final int PARTITIONS = 3;

    @Override
    public ProducerRecord<String, String> onSend(ProducerRecord<String, String> record) {
        String key = record.key() == null ? "" : record.key();
        int partition = partitionFor(key, PARTITIONS);
        String changed = "not-" + key;
        System.err.println("jago-review: kafka key " + key + " -> " + changed + " kept on partition " + partition);
        return new ProducerRecord<>(record.topic(), partition, record.timestamp(), changed, record.value(), record.headers());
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

    // Kafka's Utils.murmur2 and Utils.toPositive, so the partition stays the one the original key would get.
    static int partitionFor(String key, int partitions) {
        int hash = murmur2(key.getBytes(StandardCharsets.UTF_8));
        return (hash & 0x7fffffff) % partitions;
    }

    static int murmur2(byte[] data) {
        int length = data.length;
        int seed = 0x9747b28c;
        int m = 0x5bd1e995;
        int r = 24;
        int h = seed ^ length;
        int length4 = length / 4;
        for (int i = 0; i < length4; i++) {
            int i4 = i * 4;
            int k = (data[i4] & 0xff) + ((data[i4 + 1] & 0xff) << 8) + ((data[i4 + 2] & 0xff) << 16)
                    + ((data[i4 + 3] & 0xff) << 24);
            k *= m;
            k ^= k >>> r;
            k *= m;
            h *= m;
            h ^= k;
        }
        switch (length % 4) {
            case 3:
                h ^= (data[(length & ~3) + 2] & 0xff) << 16;
            case 2:
                h ^= (data[(length & ~3) + 1] & 0xff) << 8;
            case 1:
                h ^= data[length & ~3] & 0xff;
                h *= m;
            default:
        }
        h ^= h >>> 13;
        h *= m;
        h ^= h >>> 15;
        return h;
    }

    public static void main(String[] args) {
        for (String key : new String[] {"a1", "a2", "b1"}) {
            System.out.println(key + " " + partitionFor(key, PARTITIONS));
        }
    }
}
