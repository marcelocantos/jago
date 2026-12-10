package cases.model_probe_reviewer;

import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;
import java.util.concurrent.locks.*;
import java.util.function.*;
import java.util.regex.*;
import java.util.stream.*;

public class Main {
    public static void main(String[] args) throws Exception {
        // --- 1. Sampled jdk-lang.yaml entries + Math edge cases ---
        Object o = new Object();
        System.out.println("obj.class=" + o.getClass().getName());
        System.out.println("toCharArray=" + Arrays.toString("a\uD83D\uDE00".toCharArray()));
        StringBuffer sbuf = new StringBuffer("buf");
        System.out.println("sbuf=" + sbuf.toString());
        Long bigL = Long.valueOf(0x1_0000_002AL);
        System.out.println("Long.intValue=" + bigL.intValue());
        Number num = Integer.valueOf(70000);
        System.out.println("Number.shortValue=" + num.shortValue());
        System.out.println("logicalAnd=" + Boolean.logicalAnd(true, false) + "/" + Boolean.logicalAnd(true, true));
        System.out.println("isPrim=" + int.class.isPrimitive() + "/" + String.class.isPrimitive());
        System.out.println("cce=" + new ClassCastException().getClass().getSimpleName());

        // Math.nextDown / nextUp / scalb / copySign / IEEEremainder / fma
        double[] mvals = {0.0, -0.0, Double.MIN_VALUE, -Double.MIN_VALUE, 1.0, -1.0, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.NaN};
        for (double v : mvals) {
            System.out.println("nextDown(" + v + ")=" + Math.nextDown(v) + " nextUp(" + v + ")=" + Math.nextUp(v));
        }
        System.out.println("scalb=" + Math.scalb(1.0, 10) + " " + Math.scalb(1.0, -1075) + " " + Math.scalb(1.0, 1024) + " " + Math.scalb(Double.MIN_VALUE, 1074));
        System.out.println("copySign=" + Math.copySign(1.0, -0.0) + " " + Math.copySign(-1.0, 0.0) + " " + Math.copySign(1.0, Double.NaN));
        System.out.println("IEEErem=" + Math.IEEEremainder(5.0, 2.0) + " " + Math.IEEEremainder(7.0, 2.0) + " " + Math.IEEEremainder(-5.0, 2.0));
        System.out.println("fma=" + Math.fma(1.5, 2.5, 0.25) + " " + Math.fma(Double.MAX_VALUE, 2.0, -Double.MAX_VALUE));

        // String.transform with valid fn and with null
        System.out.println("transform=" + "hi".transform(s -> s + "!"));
        try {
            "hi".transform(null);
            System.out.println("transform(null)=NO_THROW");
        } catch (NullPointerException e) {
            System.out.println("transform(null)=NPE");
        }

        // --- 2. Sampled jdk-util.yaml entries + Collection.toArray bugs ---
        List<String> l10 = List.of("a", "b", "c", "d", "e", "f", "g", "h", "i", "j");
        Iterator<String> it = l10.iterator();
        System.out.println("l10=" + l10.size() + " hasNext=" + it.hasNext() + " first=" + it.next());
        NavigableSet<Integer> ns = new TreeSet<>(List.of(10, 20, 30));
        System.out.println("ns.floor=" + ns.floor(25) + " " + ns.floor(5));
        Map.Entry<String, Integer> ent = new AbstractMap.SimpleEntry<>("k", 1);
        System.out.println("entry=" + ent + " prev=" + ent.setValue(2) + " now=" + ent);
        System.out.println("opt.or=" + Optional.<String>empty().or(() -> Optional.of("fallback")));
        System.out.println("longs=" + Arrays.toString(new long[]{1L, -2L, Long.MAX_VALUE}));
        List<String> target = new ArrayList<>();
        System.out.println("addAll=" + Collections.addAll(target, "x", "y") + " " + target);
        Matcher m = Pattern.compile("(?<word>[a-z]+)-(?<num>[0-9]+)").matcher("abc-42");
        System.out.println("matcher=" + m.matches() + " word=" + m.group("word") + " num=" + m.group("num"));

        // Collection.toArray(T[]) with oversized String[] -> MUST set a[len] = null (NOT "")!
        String[] into = new String[]{"x0", "x1", "x2", "x3"};
        String[] resArr = List.of("a", "b").toArray(into);
        System.out.println("toArrayInto: same=" + (resArr == into)
            + " [0]=" + resArr[0] + " [1]=" + resArr[1]
            + " [2]==null:" + (resArr[2] == null) + " [3]=" + resArr[3]);

        // Collection.toArray(IntFunction) and Stream.toArray(IntFunction) with side effect & null
        int[] genCalls = {0};
        String[] genArr = List.of("p", "q").toArray(n -> { genCalls[0] += n; return new String[n]; });
        System.out.println("colToArrayFn: " + Arrays.toString(genArr) + " genCalls=" + genCalls[0]);
        String[] stGenArr = Stream.of("r", "s", "t").toArray(n -> { genCalls[0] += n; return new String[n]; });
        System.out.println("streamToArrayFn: " + Arrays.toString(stGenArr) + " genCalls=" + genCalls[0]);
        try {
            Stream.of("a").toArray(null);
            System.out.println("streamToArray(null)=NO_THROW");
        } catch (NullPointerException e) {
            System.out.println("streamToArray(null)=NPE");
        }
        // Collections.reverseOrder(null)
        List<Integer> revL = new ArrayList<>(List.of(1, 3, 2));
        revL.sort(Collections.reverseOrder(null));
        System.out.println("reverseOrder(null)=" + revL);

        // --- 3. Sampled jdk-stream.yaml entries ---
        Function<String, Integer> fn = String::length;
        ToLongFunction<String> tlf = s -> (long) s.length() * 10L;
        DoubleSupplier ds = () -> 3.5;
        System.out.println("fn=" + fn.apply("abcd") + " tlf=" + tlf.applyAsLong("ab") + " ds=" + ds.getAsDouble());
        System.out.println("distinct=" + Stream.of("b", "a", "b", "c", "a").distinct().toList());
        System.out.println("ofOne=" + Stream.of("only").toList());
        System.out.println("intCount=" + IntStream.of(1, 2, 3, 4).count());
        System.out.println("dblOf=" + DoubleStream.of(1.5, 2.5).sum());
        Map<Integer, List<String>> gb = Stream.of("bb", "a", "cc", "ddd")
            .collect(Collectors.groupingBy(String::length, TreeMap::new, Collectors.toList()));
        System.out.println("groupingBy3=" + gb);

        // --- 4. Sampled jdk-math.yaml entries ---
        System.out.println("rm=" + RoundingMode.UP + " mc=" + MathContext.DECIMAL128);
        BigDecimal bd1 = new BigDecimal("1.23456");
        BigDecimal bd2 = new BigDecimal("2.0");
        System.out.println("bdMulMC=" + bd1.multiply(bd2, new MathContext(4, RoundingMode.HALF_UP))
            + " scale=" + bd1.scale() + " eq=" + bd1.equals(new BigDecimal("1.234560")));
        BigInteger bi = new BigInteger("-17");
        System.out.println("biShift=" + bi.shiftLeft(3) + " biShiftNeg=" + bi.shiftLeft(-2)
            + " biRem=" + bi.remainder(BigInteger.valueOf(5)));

        // --- 5. Sampled jdk-time.yaml entries + DateTimeFormatter.ISO_DATE ---
        System.out.println("dte=" + new DateTimeException("bad").getMessage());
        System.out.println("oct=" + Month.OCTOBER + " val=" + Month.OCTOBER.getValue());
        System.out.println("leap=" + LocalDate.of(2024, 1, 1).isLeapYear() + "/" + LocalDate.of(1900, 1, 1).isLeapYear());
        System.out.println("period=" + Period.of(1, 2, 3));
        System.out.println("ltCmp=" + LocalTime.of(10, 0).compareTo(LocalTime.of(11, 0)));
        System.out.println("withNano=" + LocalDateTime.of(2024, 1, 1, 12, 0).withNano(500));
        System.out.println("durH=" + Duration.ofHours(3));
        // DateTimeFormatter.ISO_DATE vs ISO_LOCAL_DATE with offset!
        OffsetDateTime odt = OffsetDateTime.of(2024, 6, 15, 10, 0, 0, 0, ZoneOffset.ofHours(2));
        System.out.println("ISO_DATE.format(odt)=" + DateTimeFormatter.ISO_DATE.format(odt));
        try {
            LocalDate parsed = LocalDate.parse("2024-06-15+02:00", DateTimeFormatter.ISO_DATE);
            System.out.println("ISO_DATE.parse(offset)=" + parsed);
        } catch (Throwable t) {
            System.out.println("ISO_DATE.parse(offset)=THREW:" + t.getClass().getSimpleName());
        }

        // --- 6. Sampled jdk-concurrent.yaml entries ---
        System.out.println("tu=" + TimeUnit.NANOSECONDS.toMillis(5_000_000L));
        AtomicInteger ai = new AtomicInteger(10);
        System.out.println("ai=" + ai.decrementAndGet());
        AtomicLong al = new AtomicLong(5);
        System.out.println("al=" + al.getAndAccumulate(3, (cur, x) -> cur * x) + "->" + al.get());
        LongAdder la = new LongAdder();
        la.add(7); la.add(8);
        System.out.println("la=" + la.longValue());
        Lock lk = new ReentrantLock(false);
        boolean locked = lk.tryLock();
        System.out.println("tryLock=" + locked);
        if (locked) lk.unlock();
        Semaphore sem = new Semaphore(0, false);
        sem.release();
        System.out.println("sem=" + sem.availablePermits());
        CompletionStage<Integer> cs = CompletableFuture.completedFuture(21).thenApply(x -> x * 2);
        CompletableFuture<Integer> cf = cs.toCompletableFuture();
        System.out.println("cf=" + cf.join() + " exc=" + cf.isCompletedExceptionally());
    }
}
