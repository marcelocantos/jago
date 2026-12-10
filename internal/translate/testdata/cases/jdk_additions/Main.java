package cases.jdk_additions;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Period;
import java.time.temporal.ChronoField;
import java.util.ArrayList;
import java.util.Base64;
import java.util.Iterator;
import java.util.List;
import java.util.Locale;
import java.util.Properties;
import java.util.Queue;
import java.util.Set;
import java.util.concurrent.CopyOnWriteArraySet;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Executors;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Supplier;

// JDK members a service uses that had no model: Locale, Base64,
// SecureRandom, Properties and the streams that feed them,
// CopyOnWriteArraySet, LinkedBlockingQueue, ScheduledExecutorService
// with a ThreadFactory, ChronoField through LocalTime.get, Instant.MAX
// and MIN, Instant.plus(TemporalAmount).
public class Main {
    static String attempt(Supplier<Object> s) {
        try {
            return String.valueOf(s.get());
        } catch (Exception e) {
            return e.getClass().getName() + (e.getMessage() == null ? "" : ": " + e.getMessage());
        }
    }

    static void locales() {
        System.out.println(Locale.ENGLISH + " " + Locale.FRANCE + " " + Locale.ROOT + "| " + Locale.US + " " + Locale.UK + " " + Locale.GERMANY + " " + Locale.CHINA + " " + Locale.JAPAN);
        System.out.println(Locale.of("en") + " " + Locale.of("EN") + " " + Locale.of("pt", "br") + " " + Locale.of("fr", "CA") + " " + Locale.of("") + "|" + Locale.of("", "US") + " " + Locale.of("de", "DE").getLanguage() + Locale.of("de", "DE").getCountry());
        System.out.println(Locale.ENGLISH.toLanguageTag() + " " + Locale.FRANCE.toLanguageTag() + " " + Locale.ROOT.toLanguageTag() + " " + Locale.of("pt", "br").toLanguageTag() + " " + Locale.of("", "US").toLanguageTag() + " " + Locale.of("es", "419").toLanguageTag() + " " + Locale.CHINA.toLanguageTag());
        System.out.println(Locale.of("en", "US").equals(Locale.US) + " " + (Locale.of("en", "US").hashCode() == Locale.US.hashCode()) + " " + Locale.US.hashCode() + " " + Locale.ENGLISH.hashCode() + " " + Locale.ROOT.hashCode() + " " + Locale.of("en").equals(Locale.of("EN")) + " " + Locale.ENGLISH.equals(Locale.US));
        System.out.println("TITLE ıİ".toLowerCase(Locale.ROOT) + " " + "title ß".toUpperCase(Locale.ENGLISH) + " " + "ΟΣ".toLowerCase(Locale.GERMAN) + " " + "ÀB".toLowerCase(Locale.FRANCE));
        System.out.println(attempt(() -> "x".toLowerCase(null)) + " | " + attempt(() -> Locale.of(null)));
    }

    static void base64() {
        byte[][] samples = {new byte[0], "f".getBytes(StandardCharsets.UTF_8), "fo".getBytes(StandardCharsets.UTF_8), "foo".getBytes(StandardCharsets.UTF_8),
            "foob".getBytes(StandardCharsets.UTF_8), "fooba".getBytes(StandardCharsets.UTF_8), "foobar".getBytes(StandardCharsets.UTF_8), {(byte) 0xfb, (byte) 0xff, (byte) 0xbf, 0, 1, 2},
            {(byte) 0xff, (byte) 0xfe, (byte) 0xfd, (byte) 0xfc}};
        for (byte[] s : samples) {
            String std = Base64.getEncoder().encodeToString(s);
            String url = Base64.getUrlEncoder().encodeToString(s);
            String bare = Base64.getUrlEncoder().withoutPadding().encodeToString(s);
            String bareStd = Base64.getEncoder().withoutPadding().encodeToString(s);
            System.out.println(std + " " + url + " " + bare + " " + bareStd + " " + new String(Base64.getEncoder().encode(s), StandardCharsets.ISO_8859_1).equals(std) + " " + java.util.Arrays.equals(Base64.getDecoder().decode(std), s) + " " + java.util.Arrays.equals(Base64.getUrlDecoder().decode(url), s) + " " + java.util.Arrays.equals(Base64.getUrlDecoder().decode(bare), s) + " " + java.util.Arrays.equals(Base64.getDecoder().decode(bareStd), s));
        }
        String[] bad = {"Zm9v!", "Zg", "Zg=", "Zg=x", "Z", "=", "====", "Zm9vYg===", "Zm 9v", "-_-_", "+/+/", "Zm9v\u00e9", "Zh==", "Zm9vYmE=extra", "AAAA="};
        for (String b : bad) {
            System.out.println(b + " -> " + attempt(() -> java.util.Arrays.toString(Base64.getDecoder().decode(b))) + " / " + attempt(() -> java.util.Arrays.toString(Base64.getUrlDecoder().decode(b))));
        }
        System.out.println(attempt(() -> Base64.getEncoder().encodeToString(null)) + " | " + attempt(() -> Base64.getDecoder().decode((String) null)));
    }

    static void secureRandom() {
        SecureRandom r = new SecureRandom();
        byte[] a = new byte[48];
        byte[] b = new byte[48];
        r.nextBytes(a);
        r.nextBytes(b);
        System.out.println(a.length + " " + java.util.Arrays.equals(a, b) + " " + Base64.getUrlEncoder().withoutPadding().encodeToString(a).length());
        r.nextBytes(new byte[0]);
        System.out.println(attempt(() -> {
            r.nextBytes(null);
            return 0;
        }));
    }

    static void properties() throws IOException {
        String text = "# comment\n! another\n\nkey=value\nkey2 : value2\nkey3 value3\n  spaced   =   padded value  \nempty=\nnovalue\n"
            + "multi=line one \\\n    line two\\\n  line three\nunicode=caf\\u00e9 \\u20ac\nescapes=tab\\there\\nnewline\\\\backslash\\=eq\n"
            + "esc\\ key=with escaped space\nkey=overridden\ncolon\\:key=x\r\nwin=crlf\r\nlast=no newline at end";
        Properties p = new Properties();
        p.load(new ByteArrayInputStream(text.getBytes(StandardCharsets.ISO_8859_1)));
        for (String k : new String[] {"key", "key2", "key3", "spaced", "empty", "novalue", "multi", "unicode", "escapes", "esc key", "colon:key", "win", "last", "missing"}) {
            System.out.println(k + "=[" + p.getProperty(k) + "] [" + p.getProperty(k, "dflt") + "]");
        }
        System.out.println(p.size() + " " + p.setProperty("a", "b") + " " + p.setProperty("a", "c") + " " + p.getProperty("a") + " " + p.size());
        System.out.println(attempt(() -> {
            try {
                new Properties().load(new ByteArrayInputStream("bad=\\u12G4".getBytes(StandardCharsets.ISO_8859_1)));
            } catch (IOException e) {
                return "io";
            }
            return "loaded";
        }) + " | " + attempt(() -> new Properties().getProperty(null)) + " | " + attempt(() -> new Properties().setProperty("k", null)));
        Properties empty = new Properties();
        empty.load(new ByteArrayInputStream(new byte[0]));
        System.out.println(empty.size());
        // a stream, read in several ways
        // (not closed: closing a ByteArrayInputStream has no effect a
        // program can observe, so InputStream.close has no operation-level
        // evidence and is not modelled, D82)
        InputStream in = new ByteArrayInputStream(new byte[] {1, 2, (byte) 200, 4});
        System.out.println(in.available() + " " + in.read() + " " + in.read() + " " + in.read() + " " + java.util.Arrays.toString(in.readAllBytes()) + " " + in.read() + " " + in.available() + " " + in.readAllBytes().length);
        // (a resource that is not there, and String's class loader: their
        // null cannot be told from a wrong answer, so they have no
        // operation-level evidence and are not modelled, D82)
    }

    static void copyOnWrite() {
        CopyOnWriteArraySet<String> set = new CopyOnWriteArraySet<>();
        System.out.println(set.add("b") + " " + set.add("a") + " " + set.add("b") + " " + set.add("c") + " " + set + " " + set.size() + " " + set.contains("a") + " " + set.contains("z"));
        Iterator<String> it = set.iterator();
        set.add("d");
        set.remove("a");
        StringBuilder seen = new StringBuilder();
        while (it.hasNext()) {
            seen.append(it.next());
        }
        System.out.println(seen + " " + set + " " + attempt(() -> {
            Iterator<String> i2 = set.iterator();
            i2.next();
            i2.remove();
            return "removed";
        }));
        for (String s : set) {
            set.add(s + s);
        }
        System.out.println(set + " " + new CopyOnWriteArraySet<>(List.of("x", "y", "x", "z")) + " " + set.equals(new java.util.HashSet<>(set)) + " " + new CopyOnWriteArraySet<>(List.of(1, 2)).hashCode());
        set.removeIf(s -> s.length() > 1);
        System.out.println(set + " " + set.addAll(List.of("q", "b")) + " " + set + " " + set.retainAll(Set.of("q", "d")) + " " + set + " " + set.removeAll(List.of("q")) + " " + set + " " + set.containsAll(List.of("d")) + " " + set.stream().count());
        set.clear();
        System.out.println(set + " " + set.isEmpty() + " " + java.util.Arrays.toString(set.toArray()) + " " + attempt(() -> new CopyOnWriteArraySet<>(null)));
    }

    static void blockingQueue() throws Exception {
        LinkedBlockingQueue<Integer> q = new LinkedBlockingQueue<>();
        System.out.println(q.add(1) + " " + q.offer(2) + " " + q + " " + q.size() + " " + q.peek() + " " + q.poll() + " " + q.element() + " " + q.remove() + " " + q.poll() + " " + q.peek() + " " + attempt(q::remove) + " " + attempt(q::element) + " " + attempt(() -> q.add(null)));
        LinkedBlockingQueue<String> bounded = new LinkedBlockingQueue<>(2);
        System.out.println(bounded.offer("a") + " " + bounded.offer("b") + " " + bounded.offer("c") + " " + bounded.remainingCapacity() + " " + attempt(() -> bounded.add("d")) + " " + bounded.offer("e", 20, TimeUnit.MILLISECONDS) + " " + bounded.poll(20, TimeUnit.MILLISECONDS) + " " + bounded.offer("f", 20, TimeUnit.MILLISECONDS) + " " + bounded);
        List<String> drained = new ArrayList<>();
        System.out.println(bounded.drainTo(drained) + " " + drained + " " + bounded.isEmpty() + " " + bounded.poll(10, TimeUnit.MILLISECONDS) + " " + attempt(() -> new LinkedBlockingQueue<String>(0)));
        Queue<Integer> asQueue = new LinkedBlockingQueue<>(List.of());
        System.out.println(asQueue.offer(7) + " " + asQueue.contains(7) + " " + asQueue.remove(7) + " " + asQueue.isEmpty());
        // a producer and a consumer
        LinkedBlockingQueue<Integer> pipe = new LinkedBlockingQueue<>(3);
        List<Integer> got = new ArrayList<>();
        Thread consumer = new Thread(() -> {
            try {
                for (int i = 0; i < 20; i++) {
                    got.add(pipe.take());
                }
            } catch (InterruptedException e) {
                got.add(-1);
            }
        }, "consumer");
        consumer.start();
        for (int i = 0; i < 20; i++) {
            pipe.put(i);
        }
        consumer.join();
        System.out.println(got + " " + pipe.size());
        // take is interrupted
        Thread waiting = new Thread(() -> {
            try {
                pipe.take();
                got.add(-2);
            } catch (InterruptedException e) {
                got.add(-3);
            }
        });
        waiting.start();
        Thread.sleep(30);
        waiting.interrupt();
        waiting.join();
        System.out.println(got.get(got.size() - 1) + " " + Thread.interrupted());
    }

    static void scheduled() throws Exception {
        List<String> names = new ArrayList<>();
        ScheduledExecutorService ses = Executors.newSingleThreadScheduledExecutor(r -> {
            Thread t = new Thread(r, "heartbeat");
            t.setDaemon(true);
            names.add("factory");
            return t;
        });
        ScheduledFuture<?> once = ses.schedule(() -> names.add("once on " + Thread.currentThread().getName()), 20, TimeUnit.MILLISECONDS);
        System.out.println(once.get() + " " + once.isDone() + " " + once.isCancelled());
        ScheduledFuture<String> value = ses.schedule(() -> "value", 10, TimeUnit.MILLISECONDS);
        System.out.println(value.get() + " " + value.get(1, TimeUnit.SECONDS) + " " + (value.getDelay(TimeUnit.SECONDS) <= 0));
        AtomicInteger runs = new AtomicInteger();
        CountDownLatch three = new CountDownLatch(3);
        ScheduledFuture<?> periodic = ses.scheduleAtFixedRate(() -> {
            runs.incrementAndGet();
            three.countDown();
        }, 10, 10, TimeUnit.MILLISECONDS);
        System.out.println(three.await(5, TimeUnit.SECONDS) + " " + (runs.get() >= 3) + " " + periodic.isDone());
        System.out.println(periodic.cancel(false) + " " + periodic.isCancelled() + " " + periodic.isDone() + " " + periodic.cancel(false));
        int afterCancel = runs.get();
        Thread.sleep(60);
        System.out.println((runs.get() <= afterCancel + 1) + " " + attempt(() -> { try { return periodic.get(); } catch (Exception e) { throw new RuntimeException(e.getClass().getName() + (e.getMessage() == null ? "" : ": " + e.getMessage())); } }));
        AtomicInteger fails = new AtomicInteger();
        ScheduledFuture<?> failing = ses.scheduleWithFixedDelay(() -> {
            fails.incrementAndGet();
            throw new IllegalStateException("tick failed");
        }, 5, 5, TimeUnit.MILLISECONDS);
        System.out.println(attempt(() -> { try { return failing.get(); } catch (Exception e) { throw new RuntimeException(e.getClass().getName() + ": " + e.getCause()); } }) + " " + fails.get());
        ScheduledFuture<?> neverRuns = ses.schedule(() -> names.add("never"), 10, TimeUnit.SECONDS);
        ScheduledFuture<?> periodicLeft = ses.scheduleAtFixedRate(() -> { }, 10, 10, TimeUnit.SECONDS);
        System.out.println(ses.isShutdown() + " " + ses.isTerminated());
        List<Runnable> pending = ses.shutdownNow();
        System.out.println(ses.isShutdown() + " " + pending.size() + " " + neverRuns.isCancelled() + " " + periodicLeft.isCancelled() + " " + ses.awaitTermination(5, TimeUnit.SECONDS) + " " + ses.isTerminated());
        System.out.println(attempt(() -> ses.schedule(() -> { }, 1, TimeUnit.SECONDS)).startsWith("java.util.concurrent.RejectedExecutionException"));
        ScheduledExecutorService plain = Executors.newSingleThreadScheduledExecutor();
        ScheduledFuture<?> delayed = plain.schedule(() -> names.add("delayed after shutdown"), 30, TimeUnit.MILLISECONDS);
        plain.shutdown();
        System.out.println(plain.isShutdown() + " " + delayed.get() + " " + plain.awaitTermination(5, TimeUnit.SECONDS) + " " + plain.isTerminated());
        System.out.println(names);
        // submit and invokeAll work on a scheduled pool too
        ScheduledExecutorService third = Executors.newSingleThreadScheduledExecutor(Thread::new);
        System.out.println(third.submit(() -> 6 * 7).get() + " " + third.invokeAll(List.of(() -> 1, () -> 2)).size());
        third.shutdown();
        ExecutorServiceCheck.run();
    }

    static class ExecutorServiceCheck {
        static void run() throws Exception {
            java.util.concurrent.ExecutorService pool = Executors.newFixedThreadPool(2, r -> new Thread(r, "custom-worker"));
            System.out.println(pool.submit(() -> Thread.currentThread().getName()).get());
            pool.shutdown();
            java.util.concurrent.ExecutorService single = Executors.newSingleThreadExecutor(r -> new Thread(r, "custom-single"));
            System.out.println(single.submit(() -> Thread.currentThread().getName()).get());
            single.shutdown();
            java.util.concurrent.ExecutorService cached = Executors.newCachedThreadPool(r -> {
                Thread t = new Thread(r, "custom-cached");
                t.setDaemon(true);
                return t;
            });
            System.out.println(cached.submit(() -> Thread.currentThread().getName()).get());
            cached.shutdown();
        }
    }

    static void time() {
        LocalTime t = LocalTime.of(13, 45, 30, 123_456_789);
        for (ChronoField f : new ChronoField[] {ChronoField.NANO_OF_SECOND, ChronoField.MICRO_OF_SECOND, ChronoField.MILLI_OF_SECOND, ChronoField.SECOND_OF_MINUTE, ChronoField.SECOND_OF_DAY,
                ChronoField.MINUTE_OF_HOUR, ChronoField.MINUTE_OF_DAY, ChronoField.HOUR_OF_AMPM, ChronoField.CLOCK_HOUR_OF_AMPM, ChronoField.HOUR_OF_DAY, ChronoField.CLOCK_HOUR_OF_DAY, ChronoField.AMPM_OF_DAY, ChronoField.MILLI_OF_DAY}) {
            System.out.print(f + "=" + t.get(f) + "/" + t.getLong(f) + " ");
        }
        System.out.println();
        System.out.println(LocalTime.MIDNIGHT.get(ChronoField.CLOCK_HOUR_OF_DAY) + " " + LocalTime.of(0, 5).get(ChronoField.CLOCK_HOUR_OF_AMPM) + " " + LocalTime.of(12, 0).get(ChronoField.HOUR_OF_AMPM) + " " + t.getLong(ChronoField.NANO_OF_DAY) + " " + t.getLong(ChronoField.MICRO_OF_DAY));
        System.out.println(attempt(() -> t.get(ChronoField.NANO_OF_DAY)) + " | " + attempt(() -> t.get(ChronoField.MICRO_OF_DAY)) + " | " + attempt(() -> t.get(ChronoField.DAY_OF_MONTH)) + " | " + attempt(() -> t.get(ChronoField.YEAR)) + " | " + attempt(() -> t.get(null)));
        LocalDate d = LocalDate.of(2024, 2, 29);
        for (ChronoField f : new ChronoField[] {ChronoField.DAY_OF_WEEK, ChronoField.DAY_OF_MONTH, ChronoField.DAY_OF_YEAR, ChronoField.MONTH_OF_YEAR, ChronoField.YEAR, ChronoField.YEAR_OF_ERA, ChronoField.ERA, ChronoField.ALIGNED_WEEK_OF_MONTH, ChronoField.ALIGNED_WEEK_OF_YEAR, ChronoField.ALIGNED_DAY_OF_WEEK_IN_MONTH, ChronoField.ALIGNED_DAY_OF_WEEK_IN_YEAR}) {
            System.out.print(f + "=" + d.get(f) + " ");
        }
        System.out.println();
        System.out.println(d.getLong(ChronoField.EPOCH_DAY) + " " + d.getLong(ChronoField.PROLEPTIC_MONTH) + " " + attempt(() -> d.get(ChronoField.EPOCH_DAY)) + " | " + attempt(() -> d.get(ChronoField.HOUR_OF_DAY)));
        LocalDateTime dt = LocalDateTime.of(2024, 2, 29, 23, 59, 58);
        System.out.println(dt.get(ChronoField.HOUR_OF_DAY) + " " + dt.get(ChronoField.DAY_OF_MONTH) + " " + dt.getLong(ChronoField.SECOND_OF_DAY) + " " + dt.getLong(ChronoField.EPOCH_DAY) + " " + attempt(() -> dt.get(ChronoField.OFFSET_SECONDS)));
        System.out.println(ChronoField.HOUR_OF_DAY + " " + ChronoField.valueOf("MINUTE_OF_DAY") + " " + ChronoField.HOUR_OF_DAY.name() + " " + ChronoField.HOUR_OF_DAY.ordinal() + " " + ChronoField.values().length);
        System.out.println(Instant.MAX + " " + Instant.MIN + " " + Instant.MAX.getEpochSecond() + " " + Instant.MIN.getEpochSecond() + " " + Instant.MAX.isAfter(Instant.now()) + " " + Instant.MIN.isBefore(Instant.EPOCH));
        Instant base = Instant.parse("2024-01-31T10:00:00Z");
        System.out.println(base.plus(Duration.ofMinutes(90)) + " " + base.minus(Duration.ofDays(2)) + " " + base.plus(Period.ofDays(3)) + " " + base.minus(Period.ofDays(1)) + " " + base.plus(Period.ZERO) + " " + attempt(() -> base.plus(Period.ofMonths(1))) + " | " + attempt(() -> base.plus(Period.ofYears(1))) + " | " + attempt(() -> base.minus(Period.of(0, 1, 1))) + " | " + attempt(() -> Instant.MAX.plus(Duration.ofSeconds(1))));
    }

    public static void main(String[] args) throws Exception {
        locales();
        base64();
        secureRandom();
        properties();
        copyOnWrite();
        blockingQueue();
        scheduled();
        time();
    }
}
