package cases.concurrency_pipeline;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.locks.ReentrantLock;

public class Main {
    static class PingPong {
        private boolean pingTurn = true;
        private final List<String> log = new ArrayList<>();

        synchronized void play(String who, boolean ping, int rounds) throws InterruptedException {
            for (int i = 0; i < rounds; i++) {
                while (pingTurn != ping) {
                    wait();
                }
                log.add(who + i);
                pingTurn = !ping;
                notifyAll();
            }
        }
    }

    static class Account {
        private final ReentrantLock lock = new ReentrantLock();
        private long balance;
        final int id;

        Account(int id, long balance) {
            this.id = id;
            this.balance = balance;
        }

        static void transfer(Account from, Account to, long amount) {
            Account first = from.id < to.id ? from : to;
            Account second = first == from ? to : from;
            first.lock.lock();
            try {
                second.lock.lock();
                try {
                    if (from.balance >= amount) {
                        from.balance -= amount;
                        to.balance += amount;
                    }
                } finally {
                    second.lock.unlock();
                }
            } finally {
                first.lock.unlock();
            }
        }
    }

    public static void main(String[] args) throws Exception {
        PingPong game = new PingPong();
        Thread ping = new Thread(() -> {
            try {
                game.play("ping", true, 5);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
        });
        Thread pong = new Thread(() -> {
            try {
                game.play("pong", false, 5);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
        });
        pong.start();
        ping.start();
        ping.join();
        pong.join();
        System.out.println(game.log);

        ExecutorService pool = Executors.newFixedThreadPool(4);
        Account[] accounts = new Account[5];
        for (int i = 0; i < accounts.length; i++) {
            accounts[i] = new Account(i, 1000);
        }
        List<Future<?>> transfers = new ArrayList<>();
        for (int t = 0; t < 8; t++) {
            final int seed = t;
            transfers.add(pool.submit(() -> {
                int s = seed * 7919 + 13;
                for (int i = 0; i < 500; i++) {
                    s = (s * 1103515245 + 12345) & 0x7fffffff;
                    Account a = accounts[s % 5], b = accounts[(s >> 8) % 5];
                    if (a != b) {
                        Account.transfer(a, b, 1 + (s >> 16) % 50);
                    }
                }
            }));
        }
        for (Future<?> f : transfers) {
            f.get(30, TimeUnit.SECONDS);
        }
        long total = 0;
        boolean nonNegative = true;
        for (Account a : accounts) {
            total += a.balance;
            nonNegative &= a.balance >= 0;
        }
        System.out.println(total + " " + nonNegative);

        ConcurrentHashMap<String, AtomicLong> wordCounts = new ConcurrentHashMap<>();
        String[] docs = {"the cat sat on the mat", "the dog ate the bone", "a cat and a dog", "the end"};
        CountDownLatch counted = new CountDownLatch(docs.length);
        for (String doc : docs) {
            pool.execute(() -> {
                for (String w : doc.split(" ")) {
                    wordCounts.computeIfAbsent(w, k -> new AtomicLong()).incrementAndGet();
                }
                counted.countDown();
            });
        }
        counted.await();
        Map<String, Long> sorted = new TreeMap<>();
        wordCounts.forEach((k, v) -> sorted.put(k, v.get()));
        System.out.println(sorted);

        List<CompletableFuture<Integer>> stages = new ArrayList<>();
        AtomicInteger calls = new AtomicInteger();
        for (int i = 1; i <= 6; i++) {
            final int n = i;
            stages.add(CompletableFuture.supplyAsync(() -> {
                calls.incrementAndGet();
                return n * n;
            }, pool).thenApplyAsync(x -> x + 1, pool).thenCombine(CompletableFuture.completedFuture(10), (x, y) -> x * y));
        }
        CompletableFuture<Integer> sum = CompletableFuture.allOf(stages.toArray(new CompletableFuture[0])).thenApply(v -> {
            int s = 0;
            for (CompletableFuture<Integer> st : stages) {
                s += st.join();
            }
            return s;
        });
        List<Integer> results = new ArrayList<>();
        for (CompletableFuture<Integer> st : stages) {
            results.add(st.get());
        }
        System.out.println(sum.get() + " " + calls.get() + " " + results);
        pool.shutdown();
        System.out.println(pool.awaitTermination(10, TimeUnit.SECONDS) + " " + pool.isTerminated());
    }
}
