package cases.iterators_custom;

import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;
import java.util.NoSuchElementException;
import java.util.function.Function;
import java.util.function.Predicate;

public class Main {
    static <T> Iterable<T> filter(Iterable<T> source, Predicate<? super T> keep) {
        return () -> new Iterator<T>() {
            final Iterator<T> it = source.iterator();
            T next;
            boolean ready;

            @Override
            public boolean hasNext() {
                while (!ready && it.hasNext()) {
                    T candidate = it.next();
                    if (keep.test(candidate)) {
                        next = candidate;
                        ready = true;
                    }
                }
                return ready;
            }

            @Override
            public T next() {
                if (!hasNext()) {
                    throw new NoSuchElementException();
                }
                ready = false;
                return next;
            }
        };
    }

    static <T, R> Iterable<R> map(Iterable<T> source, Function<? super T, ? extends R> f) {
        return () -> {
            Iterator<T> it = source.iterator();
            return new Iterator<R>() {
                public boolean hasNext() {
                    return it.hasNext();
                }

                public R next() {
                    return f.apply(it.next());
                }
            };
        };
    }

    static Iterable<Integer> range(int from, int to, int step) {
        return () -> new Iterator<Integer>() {
            int cur = from;

            public boolean hasNext() {
                return step > 0 ? cur < to : cur > to;
            }

            public Integer next() {
                int v = cur;
                cur += step;
                return v;
            }
        };
    }

    static <T> Iterable<List<T>> chunks(List<T> items, int size) {
        return () -> new Iterator<List<T>>() {
            int pos;

            public boolean hasNext() {
                return pos < items.size();
            }

            public List<T> next() {
                List<T> chunk = items.subList(pos, Math.min(pos + size, items.size()));
                pos += size;
                return new ArrayList<>(chunk);
            }
        };
    }

    static class Fib implements Iterable<Long> {
        final int count;

        Fib(int count) {
            this.count = count;
        }

        @Override
        public Iterator<Long> iterator() {
            return new Iterator<>() {
                long a = 0, b = 1;
                int produced;

                public boolean hasNext() {
                    return produced < count;
                }

                public Long next() {
                    long v = a;
                    a = b;
                    b = v + b;
                    produced++;
                    return v;
                }
            };
        }
    }

    public static void main(String[] args) {
        StringBuilder sb = new StringBuilder();
        for (int v : filter(range(0, 20, 1), x -> x % 3 == 0)) {
            sb.append(v).append(' ');
        }
        for (String s : map(filter(range(10, 0, -2), x -> x != 6), x -> "<" + x + ">")) {
            sb.append(s);
        }
        long sum = 0;
        for (long f : new Fib(50)) {
            sum += f;
        }
        List<Integer> items = new ArrayList<>();
        range(1, 8, 1).forEach(items::add);
        List<String> chunked = new ArrayList<>();
        for (List<Integer> c : chunks(items, 3)) {
            chunked.add(c.toString());
        }
        Iterable<Integer> evens = filter(items, x -> x % 2 == 0);
        Iterator<Integer> it = evens.iterator();
        int first = it.next();
        boolean more = it.hasNext() && it.hasNext();
        int count = 0;
        for (Integer ignored : evens) {
            count++;
        }
        System.out.println(sb + " " + sum + " " + chunked + " " + first + more + count + " " + map(new Fib(8), x -> x * x).iterator().next());
        Iterator<Integer> exhausted = filter(List.of(1, 3), x -> x > 5).iterator();
        try {
            exhausted.next();
        } catch (NoSuchElementException e) {
            System.out.println("exhausted " + exhausted.hasNext());
        }
        Iterator<Integer> removing = new ArrayList<>(items).iterator();
        try {
            map(items, x -> x).iterator().remove();
        } catch (UnsupportedOperationException e) {
            System.out.println("remove " + e.getMessage() + " " + removing.next());
        }
    }
}
