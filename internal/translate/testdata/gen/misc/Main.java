package gen.misc;

import gen.common.Out;
import gen.common.Rng;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Base64;
import java.util.Comparator;
import java.util.List;
import java.util.NoSuchElementException;
import java.util.Objects;
import java.util.Optional;
import java.util.OptionalDouble;
import java.util.OptionalInt;
import java.util.OptionalLong;
import java.util.StringJoiner;
import java.util.UUID;
import java.util.function.Supplier;

/**
 * Optional and its primitive forms, Objects, Arrays over every
 * primitive and reference array with in- and out-of-range indexes,
 * UUID, Base64 (basic and URL, with and without padding, malformed
 * input) and StringJoiner.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Out.val(s.get());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static Object obj() {
        Object[] os = {null, "a", "b", "", 1, 2, 1L, 'c', 2.5, List.of(1, 2), "a", 7};
        return os[rng.nextInt(os.length)];
    }

    static int idx(int n) {
        return rng.chance(80) ? rng.between(0, n) : new int[] {-1, n + 1, Integer.MIN_VALUE, Integer.MAX_VALUE, n + 5}[rng.nextInt(5)];
    }

    static int[] ints() {
        int[] a = new int[rng.between(0, 7)];
        for (int i = 0; i < a.length; i++) {
            a[i] = rng.between(-5, 5);
        }
        return a;
    }

    static void opOptional() {
        Object v = obj();
        switch (rng.nextInt(16)) {
            case 0: r("Optional.ofNullable(" + v + ")", () -> {
                Optional<Object> o = Optional.ofNullable(v);
                return o + " " + o.isPresent() + " " + o.isEmpty() + " " + o.hashCode() + " " + o.equals(Optional.ofNullable(v)) + " " + o.equals(v);
            }); break;
            case 1: r("Optional.of(" + v + ")", () -> Optional.of(v).toString()); break;
            case 2: r("Optional.ofNullable(" + v + ").get()", () -> Optional.ofNullable(v).get()); break;
            case 3: r("Optional.ofNullable(" + v + ").orElseThrow()", () -> Optional.ofNullable(v).orElseThrow()); break;
            case 4: r("Optional.ofNullable(" + v + ").orElseThrow(supplier)", () -> Optional.ofNullable(v).orElseThrow(() -> new IllegalStateException("none"))); break;
            case 5: r("Optional.ofNullable(" + v + ").map/filter/flatMap", () -> {
                Optional<Object> o = Optional.ofNullable(v);
                return o.map(x -> x + "!") + " " + o.map(x -> null) + " " + o.filter(x -> x instanceof String) + " " + o.flatMap(x -> Optional.of(x.hashCode())) + " " + o.or(() -> Optional.of("alt"));
            }); break;
            case 6: r("Optional.ofNullable(" + v + ").orElse/orElseGet", () -> Optional.ofNullable(v).orElse("else") + " " + Optional.ofNullable(v).orElseGet(() -> "got") + " " + Optional.empty().orElse(null)); break;
            case 7: r("Optional.ofNullable(" + v + ").ifPresent", () -> {
                StringBuilder b = new StringBuilder();
                Optional.ofNullable(v).ifPresent(x -> b.append("present ").append(x));
                Optional.ofNullable(v).ifPresentOrElse(x -> b.append(" yes"), () -> b.append(" no"));
                return b.toString() + " " + Optional.ofNullable(v).stream().count();
            }); break;
            case 8: r("Optional.ofNullable(" + v + ").flatMap(null)", () -> Optional.ofNullable(v).flatMap(x -> null)); break;
            case 9: {
                int i = rng.between(-3, 3);
                boolean e = rng.chance(30);
                r("OptionalInt " + (e ? "empty" : i), () -> {
                    OptionalInt o = e ? OptionalInt.empty() : OptionalInt.of(i);
                    return o.toString() + " " + o.isPresent() + " " + o.isEmpty() + " " + o.orElse(9) + " " + o.orElseGet(() -> 8) + " " + o.hashCode() + " " + o.equals(OptionalInt.of(i)) + " " + o.getAsInt();
                });
                break;
            }
            case 10: {
                int i = rng.between(-3, 3);
                r("OptionalInt.empty().orElseThrow()", () -> OptionalInt.empty().orElseThrow() + i);
                break;
            }
            case 11: {
                long l = rng.nextLong() >> 40;
                boolean e = rng.chance(30);
                r("OptionalLong " + (e ? "empty" : l), () -> {
                    OptionalLong o = e ? OptionalLong.empty() : OptionalLong.of(l);
                    return o.toString() + " " + o.isPresent() + " " + o.isEmpty() + " " + o.orElse(9) + " " + o.orElseGet(() -> 8) + " " + o.hashCode() + " " + o.equals(OptionalLong.of(l)) + " " + o.getAsLong();
                });
                break;
            }
            case 12: r("OptionalLong.empty().orElseThrow()", () -> OptionalLong.empty().orElseThrow()); break;
            case 13: {
                double d = rng.chance(20) ? Double.NaN : rng.between(-8, 8) / 4.0;
                boolean e = rng.chance(30);
                r("OptionalDouble " + (e ? "empty" : d), () -> {
                    OptionalDouble o = e ? OptionalDouble.empty() : OptionalDouble.of(d);
                    return o.toString() + " " + o.isPresent() + " " + o.isEmpty() + " " + o.orElse(9) + " " + o.orElseGet(() -> 8) + " " + o.hashCode() + " " + o.equals(OptionalDouble.of(d)) + " " + o.getAsDouble();
                });
                break;
            }
            case 14: r("OptionalDouble.empty().orElseThrow()", () -> OptionalDouble.empty().orElseThrow()); break;
            default: r("Optional.empty()", () -> Optional.empty() + " " + Optional.empty().hashCode() + " " + Optional.empty().equals(Optional.ofNullable(null)));
        }
    }

    static void opObjects() {
        Object a = obj(), b = obj();
        switch (rng.nextInt(10)) {
            case 0: r("Objects.equals(" + a + ", " + b + ")", () -> Objects.equals(a, b) + " " + Objects.deepEquals(a, b) + " " + Objects.hashCode(a) + " " + Objects.isNull(a) + " " + Objects.nonNull(a)); break;
            case 1: r("Objects.hash(" + a + ", " + b + ")", () -> Objects.hash(a, b) + " " + Objects.hash() + " " + Objects.hash((Object) null)); break;
            case 2: r("Objects.toString(" + a + ")", () -> Objects.toString(a) + " " + Objects.toString(a, "dflt")); break;
            case 3: r("Objects.requireNonNull(" + a + ")", () -> Objects.requireNonNull(a)); break;
            case 4: r("Objects.requireNonNull(" + a + ", msg)", () -> Objects.requireNonNull(a, "must not be null")); break;
            case 5: r("Objects.requireNonNullElse(" + a + ", " + b + ")", () -> Objects.requireNonNullElse(a, b)); break;
            case 6: r("Objects.requireNonNullElseGet(" + a + ", () -> " + b + ")", () -> Objects.requireNonNullElseGet(a, () -> b)); break;
            case 7: {
                String x = rng.chance(80) ? "s" + rng.nextInt(4) : null, y = rng.chance(80) ? "s" + rng.nextInt(4) : null;
                r("Objects.compare(" + x + ", " + y + ")", () -> Integer.signum(Objects.compare(x, y, Comparator.nullsFirst(Comparator.naturalOrder()))));
                break;
            }
            case 8: {
                int[] p = ints(), q = ints();
                r("Objects.deepEquals arrays " + Arrays.toString(p) + " " + Arrays.toString(q), () -> Objects.deepEquals(p, q) + " " + Objects.deepEquals(new Object[] {p}, new Object[] {q.clone()}) + " " + Objects.equals(p, p));
                break;
            }
            default: r("Objects.requireNonNullElse(null, null)", () -> Objects.requireNonNullElse(null, null));
        }
    }

    static void opArrays() {
        int[] a = ints();
        int[] b = rng.chance(30) ? a.clone() : ints();
        int i = idx(a.length), j = idx(a.length);
        switch (rng.nextInt(22)) {
            case 0: r("sort/binarySearch " + Arrays.toString(a), () -> {
                int[] c = a.clone();
                Arrays.sort(c);
                int key = rng.between(-6, 6);
                return Arrays.toString(c) + " " + key + "->" + Arrays.binarySearch(c, key);
            }); break;
            case 1: r("sort range " + Arrays.toString(a) + " " + i + " " + j, () -> {
                int[] c = a.clone();
                Arrays.sort(c, i, j);
                return Arrays.toString(c);
            }); break;
            case 2: {
                // A length the heap may or may not hold is not generated:
                // only small ones and those past HotSpot's array limit.
                int len = j == Integer.MAX_VALUE ? j : (j == Integer.MIN_VALUE ? j : j - 2);
                r("copyOf " + Arrays.toString(a) + " " + len, () -> Arrays.toString(Arrays.copyOf(a, len)));
                break;
            }
            case 3: {
                int to = j;
                long size = (long) to - i;
                if (size > a.length + 5 && (int) (to - i) >= 0 && (int) (to - i) <= Integer.MAX_VALUE - 2) {
                    to = a.length + 1;
                }
                int t = to;
                r("copyOfRange " + Arrays.toString(a) + " " + i + " " + t, () -> Arrays.toString(Arrays.copyOfRange(a, i, t)));
                break;
            }
            case 4: r("equals/hashCode " + Arrays.toString(a) + " " + Arrays.toString(b), () -> Arrays.equals(a, b) + " " + Arrays.hashCode(a) + " " + Arrays.equals(a, null) + " " + Arrays.hashCode((int[]) null)); break;
            case 5: r("fill " + Arrays.toString(a) + " " + i + " " + j, () -> {
                int[] c = a.clone();
                Arrays.fill(c, 7);
                int[] d = a.clone();
                Arrays.fill(d, i, j, 9);
                return Arrays.toString(c) + " " + Arrays.toString(d);
            }); break;
            case 6: r("stream " + Arrays.toString(a), () -> Arrays.stream(a).sum() + " " + Arrays.stream(new String[] {"x", "y"}).count()); break;
            case 7: {
                long[] l = new long[a.length];
                for (int k = 0; k < a.length; k++) {
                    l[k] = a[k] * 1000000000000L;
                }
                r("long[] " + Arrays.toString(l), () -> {
                    long[] c = l.clone();
                    Arrays.sort(c);
                    long[] d = Arrays.copyOf(c, j);
                    Arrays.fill(d, 3L);
                    long[] e = c.clone();
                    Arrays.fill(e, 0, Math.min(i, e.length), 4L);
                    long[] f = l.clone();
                    Arrays.sort(f, 0, Math.min(i, f.length));
                    return Arrays.toString(c) + " " + Arrays.binarySearch(c, 0L) + " " + Arrays.toString(d) + " " + Arrays.toString(e) + " " + Arrays.toString(f) + " " + Arrays.equals(l, c);
                });
                break;
            }
            case 8: {
                char[] c = new char[a.length];
                for (int k = 0; k < a.length; k++) {
                    c[k] = (char) ('m' + a[k]);
                }
                r("char[] " + new String(c), () -> {
                    char[] s = c.clone();
                    Arrays.sort(s);
                    char[] t = Arrays.copyOf(s, j);
                    Arrays.fill(t, 'z');
                    char[] u = c.clone();
                    Arrays.fill(u, 0, Math.min(i, u.length), 'q');
                    char[] w = c.clone();
                    Arrays.sort(w, 0, Math.min(i, w.length));
                    return Arrays.toString(s) + " " + Arrays.binarySearch(s, 'm') + " " + Arrays.toString(t) + " " + Arrays.toString(u) + " " + new String(w) + " " + Arrays.equals(c, s);
                });
                break;
            }
            case 9: {
                double[] d = new double[a.length];
                for (int k = 0; k < a.length; k++) {
                    d[k] = a[k] == 0 ? (rng.chance(50) ? -0.0 : Double.NaN) : a[k] / 2.0;
                }
                r("double[] " + Arrays.toString(d), () -> {
                    double[] s = d.clone();
                    Arrays.sort(s);
                    double[] t = d.clone();
                    Arrays.fill(t, 1.5);
                    double[] u = d.clone();
                    Arrays.fill(u, 0, Math.min(i, u.length), -1.0);
                    return Arrays.toString(s) + " " + Arrays.binarySearch(s, 0.5) + " " + Arrays.toString(t) + " " + Arrays.toString(u);
                });
                break;
            }
            case 10: {
                boolean[] z = new boolean[a.length];
                short[] sh = new short[a.length];
                byte[] by = new byte[a.length];
                float[] fl = new float[a.length];
                for (int k = 0; k < a.length; k++) {
                    z[k] = a[k] > 0;
                    sh[k] = (short) (a[k] * 1000);
                    by[k] = (byte) (a[k] * 30);
                    fl[k] = a[k] / 3f;
                }
                r("boolean/short/byte/float[] of " + Arrays.toString(a), () -> {
                    boolean[] z2 = z.clone();
                    Arrays.fill(z2, true);
                    boolean[] z3 = z.clone();
                    Arrays.fill(z3, 0, Math.min(i, z3.length), false);
                    return Arrays.toString(z) + " " + Arrays.toString(z2) + " " + Arrays.toString(z3) + " " + Arrays.equals(z, z2) + " " + Arrays.toString(sh) + " " + Arrays.equals(sh, sh.clone())
                        + " " + Arrays.toString(by) + " " + Arrays.equals(by, new byte[by.length]) + " " + Arrays.toString(fl);
                });
                break;
            }
            case 11: {
                String[] s = new String[a.length];
                for (int k = 0; k < a.length; k++) {
                    s[k] = a[k] == 0 ? null : "s" + a[k];
                }
                r("String[] " + Arrays.toString(s), () -> {
                    String[] c = s.clone();
                    Arrays.sort(c, Comparator.nullsLast(Comparator.reverseOrder()));
                    String[] d = Arrays.copyOf(s, j);
                    return Arrays.toString(c) + " " + Arrays.toString(d) + " " + Arrays.equals(s, c) + " " + Arrays.hashCode(s) + " " + Arrays.deepToString(new Object[] {s, a, null}) + " " + Arrays.deepEquals(new Object[] {s}, new Object[] {s.clone()});
                });
                break;
            }
            case 12: {
                String[] s = new String[a.length];
                for (int k = 0; k < a.length; k++) {
                    s[k] = "t" + a[k];
                }
                r("sort String[] natural " + Arrays.toString(s), () -> {
                    Arrays.sort(s);
                    return Arrays.toString(s);
                });
                break;
            }
            case 13: r("toString(int[] null)", () -> Arrays.toString((int[]) null) + " " + Arrays.toString((Object[]) null) + " " + Arrays.deepToString(null)); break;
            case 14: r("asList " + Arrays.toString(a), () -> Arrays.asList(1, 2, 3).toString()); break;
            case 15: r("Arrays.toString(Object[] self)", () -> {
                Object[] self = new Object[2];
                self[0] = self;
                self[1] = "x";
                return Arrays.deepToString(self);
            }); break;
            default: r("sort with comparator " + Arrays.toString(a), () -> {
                Integer[] c = new Integer[a.length];
                for (int k = 0; k < a.length; k++) {
                    c[k] = a[k];
                }
                Arrays.sort(c, Comparator.reverseOrder());
                return Arrays.toString(c) + " " + Arrays.stream(c).count();
            });
        }
    }

    static void opUUID() {
        long hi = rng.nextLong(), lo = rng.nextLong();
        switch (rng.nextInt(6)) {
            case 0: r("new UUID(" + hi + ", " + lo + ")", () -> {
                UUID u = new UUID(hi, lo);
                return u + " " + u.version() + " " + u.variant() + " " + u.hashCode() + " " + u.getMostSignificantBits() + " " + u.getLeastSignificantBits();
            }); break;
            case 1: {
                String[] ts = {"123e4567-e89b-12d3-a456-426614174000", "123E4567-E89B-12D3-A456-426614174000", "1-2-3-4-5", "123e4567e89b12d3a456426614174000", "", "xyz", "123e4567-e89b-12d3-a456-4266141740001",
                    "00000000-0000-0000-0000-000000000000", "ffffffff-ffff-ffff-ffff-ffffffffffff", "123e4567-e89b-12d3-a456-42661417400g", "-1-1-1-1", "123456789-1-1-1-1"};
                String t = ts[rng.nextInt(ts.length)];
                r("UUID.fromString(\"" + t + "\")", () -> {
                    UUID u = UUID.fromString(t);
                    return u + " " + u.version() + " " + u.variant() + " " + u.equals(new UUID(u.getMostSignificantBits(), u.getLeastSignificantBits())) + " " + u.compareTo(new UUID(hi, lo));
                });
                break;
            }
            case 2: {
                String name = "name" + rng.nextInt(50);
                r("UUID.nameUUIDFromBytes(" + name + ")", () -> UUID.nameUUIDFromBytes(name.getBytes(StandardCharsets.UTF_8)).toString());
                break;
            }
            case 3: r("UUID.randomUUID() shape", () -> {
                UUID u = UUID.randomUUID();
                return u.version() + " " + u.variant() + " " + u.toString().length() + " " + u.equals(u);
            }); break;
            default: r("UUID compare " + hi + " " + lo, () -> Integer.signum(new UUID(hi, lo).compareTo(new UUID(lo, hi))) + " " + new UUID(hi, lo).equals(new UUID(hi, lo)));
        }
    }

    static void opBase64() {
        byte[] data = new byte[rng.between(0, 12)];
        for (int k = 0; k < data.length; k++) {
            data[k] = (byte) rng.between(-128, 127);
        }
        int which = rng.nextInt(4);
        Base64.Encoder enc = which == 0 ? Base64.getEncoder() : which == 1 ? Base64.getUrlEncoder() : which == 2 ? Base64.getEncoder().withoutPadding() : Base64.getUrlEncoder().withoutPadding();
        Base64.Decoder dec = rng.chance(50) ? Base64.getDecoder() : Base64.getUrlDecoder();
        String dn = dec == Base64.getDecoder() ? "basic" : "url";
        switch (rng.nextInt(4)) {
            case 0: r("encode " + Arrays.toString(data) + " with " + which, () -> enc.encodeToString(data) + " " + Arrays.toString(enc.encode(data))); break;
            case 1: r("round trip " + Arrays.toString(data) + " " + which + " " + dn, () -> Arrays.toString(dec.decode(enc.encodeToString(data))) + " " + Arrays.toString(dec.decode(enc.encode(data)))); break;
            default: {
                String[] ts = {"", "QQ==", "QQ", "QQ=", "QUJD", "QUJDRA==", "QUJDRA", "Q", "QUJ*", "QU=J", "+/+/", "-_-_", "QUJDRA===", "QQ==QQ==", " QUJD", "QUJD\n", "====", "Q===", "QUI=", "QUJ="};
                String t = ts[rng.nextInt(ts.length)];
                r(dn + ".decode(\"" + t.replace("\n", "\\n") + "\")", () -> Arrays.toString(dec.decode(t)) + " " + Arrays.toString(dec.decode(t.getBytes(StandardCharsets.ISO_8859_1))));
            }
        }
    }

    static void opJoiner() {
        List<String> parts = new ArrayList<>();
        int n = rng.between(0, 4);
        for (int k = 0; k < n; k++) {
            parts.add(rng.chance(80) ? "p" + k : "");
        }
        boolean affix = rng.chance(50);
        boolean emptyValue = rng.chance(40);
        r("StringJoiner " + parts + " " + affix + " " + emptyValue, () -> {
            StringJoiner j = affix ? new StringJoiner(", ", "[", "]") : new StringJoiner("|");
            if (emptyValue) {
                j.setEmptyValue("EMPTY");
            }
            String before = j.toString() + " " + j.length();
            for (String p : parts) {
                j.add(p);
            }
            return before + " " + j + " " + j.length();
        });
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 25) {
                opOptional();
            } else if (k < 40) {
                opObjects();
            } else if (k < 70) {
                opArrays();
            } else if (k < 80) {
                opUUID();
            } else if (k < 92) {
                opBase64();
            } else {
                opJoiner();
            }
        }
        Out.flush();
    }
}
