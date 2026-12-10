package cases.model_probe2_reviewer;

import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;
import java.util.concurrent.locks.*;

public class Main {
    public static void main(String[] args) throws Exception {
        // Check Collection.toArray(IntFunction) with side-effecting non-zero counter and null
        int[] colCalled = {0};
        String[] arr = List.of("p", "q").toArray(n -> { colCalled[0]++; return new String[n]; });
        System.out.println("colToArrayFnCalled=" + colCalled[0] + " arr=" + Arrays.toString(arr));
        try {
            List.of("p").toArray((java.util.function.IntFunction<String[]>) null);
            System.out.println("colToArray(null)=NO_THROW");
        } catch (NullPointerException e) {
            System.out.println("colToArray(null)=NPE");
        }

        // Check DateTimeFormatter.ISO_DATE.parse with offset isolated
        try {
            LocalDate parsed = LocalDate.parse("2024-06-15+02:00", DateTimeFormatter.ISO_DATE);
            System.out.println("ISO_DATE.parse(offset)=" + parsed);
        } catch (Throwable t) {
            System.out.println("ISO_DATE.parse(offset)=THREW:" + t.getClass().getSimpleName());
        }

        // Check concurrent sampled entries (reached after ISO_DATE didn't abort)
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

        // Check Math.nextUp / nextDown float32 edge cases
        float[] fvals = {0.0f, -0.0f, Float.MIN_VALUE, -Float.MIN_VALUE, Float.POSITIVE_INFINITY, Float.NEGATIVE_INFINITY, Float.NaN};
        for (float v : fvals) {
            System.out.println("fnextDown(" + v + ")=" + Math.nextDown(v) + " fnextUp(" + v + ")=" + Math.nextUp(v));
        }

        // Check Math.nextUp(-Double.MIN_VALUE) sign bit!
        System.out.println("signBit nextUp(-MIN_VALUE)=" + Double.doubleToRawLongBits(Math.nextUp(-Double.MIN_VALUE)));
        System.out.println("signBit nextDown(+MIN_VALUE)=" + Double.doubleToRawLongBits(Math.nextDown(Double.MIN_VALUE)));
        System.out.println("signBit fnextUp(-MIN_VALUE)=" + Float.floatToIntBits(Math.nextUp(-Float.MIN_VALUE)));
        System.out.println("signBit fnextDown(+MIN_VALUE)=" + Float.floatToIntBits(Math.nextDown(Float.MIN_VALUE)));
    }
}
