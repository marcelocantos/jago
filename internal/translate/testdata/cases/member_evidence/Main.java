package cases.member_evidence;

import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.util.IntSummaryStatistics;
import java.util.Locale;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicIntegerArray;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.atomic.LongAdder;
import java.util.function.BooleanSupplier;
import java.util.function.DoubleSupplier;
import java.util.function.LongSupplier;
import java.util.function.ToIntBiFunction;
import java.util.regex.Pattern;

// Operation-level evidence (D82) for members whose only uses in the other
// cases and generators could not show a wrong result: each is called here
// where its result or effect is printed, directly and, for the Object
// overrides, through Object and string concatenation as well.
public class Main {
    enum E { A, B }

    public static void main(String[] args) throws Exception {
        System.out.print('c');
        System.out.print((Object) "o");
        System.out.println();
        System.out.println(new IllegalStateException(new RuntimeException("cause")).getMessage());
        System.out.println(E.A.hashCode() == System.identityHashCode(E.A));
        LinkedBlockingQueue<String> q = new LinkedBlockingQueue<>();
        q.add("x");
        System.out.println(q.poll(50, TimeUnit.MILLISECONDS) + " " + q.poll(10, TimeUnit.MILLISECONDS));
        Thread t = new Thread(() -> { });
        t.setDaemon(true);
        System.out.println(t.isDaemon());
        BooleanSupplier bs = () -> q.isEmpty();
        DoubleSupplier ds = () -> 1.5;
        LongSupplier ls = () -> 7L;
        ToIntBiFunction<String, String> f = (a, b) -> a.length() * 10 + b.length();
        System.out.println(bs.getAsBoolean() + " " + ds.getAsDouble() + " " + ls.getAsLong() + " " + f.applyAsInt("ab", "c"));
        AtomicInteger ai = new AtomicInteger(5);
        AtomicLong al = new AtomicLong(6);
        AtomicBoolean ab = new AtomicBoolean();
        ab.getAndSet(true);
        AtomicReference<String> ar = new AtomicReference<>("r");
        AtomicIntegerArray aia = new AtomicIntegerArray(2);
        aia.set(0, 1);
        aia.set(1, 2);
        LongAdder la = new LongAdder();
        la.add(9);
        System.out.println(ai.toString() + al.toString() + ab.toString() + ar.toString() + aia.toString() + la.toString());
        Object[] objs = {ai, al, ab, ar, aia, la};
        StringBuilder via = new StringBuilder();
        for (Object o : objs) via.append(o).append(' ').append(String.valueOf(o)).append(' ').append(o.toString()).append(';');
        System.out.println(via);
        System.out.println(Locale.US.toString() + " " + Locale.UK + " " + Locale.ROOT.toString().isEmpty());
        IntSummaryStatistics st = java.util.stream.IntStream.of(3, -1).summaryStatistics();
        System.out.println(st.toString() + " | " + st);
        Charset utf8 = StandardCharsets.UTF_8;
        Object cs = utf8;
        System.out.println(utf8.toString() + " " + cs + " " + utf8.equals(StandardCharsets.UTF_8) + " " + cs.equals(StandardCharsets.ISO_8859_1) + " " + utf8.hashCode() + " " + cs.hashCode());
        System.out.println(String.class.toString() + " " + int[].class + " " + Runnable.class.toString());
        java.util.Date d1 = new java.util.Date(86_400_000L * 400 + 3_723_000L);
        java.util.Date d2 = java.util.Date.from(java.time.Instant.ofEpochSecond(5));
        Object od = d1;
        System.out.println(d1.toString() + " " + od + " " + d1.getTime() + " " + d1.after(d2) + " " + d1.before(d2) + " " + d1.compareTo(d2) + " " + d2.compareTo(d1));
        System.out.println(d1.equals(new java.util.Date(d1.getTime())) + " " + od.equals(d2) + " " + d1.hashCode() + " " + od.hashCode() + " " + d2.toInstant());
        d2.setTime(9_000L);
        System.out.println(d2.getTime() + " " + d2);
        var m = Pattern.compile("a(b)").matcher("xab");
        System.out.println(m.toString() + " " + m.find() + " " + m);
    }
}
