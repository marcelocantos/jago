package gen.uri;

import gen.common.Out;
import gen.common.Rng;
import java.net.URI;
import java.net.URISyntaxException;
import java.util.ArrayList;
import java.util.List;

/**
 * java.net.URI (round 3, finding 4): URI strings drawn from the grammar
 * of RFC 2396 as the JDK parses it (schemes, server and registry
 * authorities, IPv4 and IPv6 hosts with scope ids, ports, paths with dot
 * segments and empty segments, queries, fragments, percent-escapes in
 * both hex cases, invalid escapes, non-ASCII and illegal characters, lone
 * surrogates, opaque URIs), parsed with new URI and URI.create; every
 * modelled getter, raw and decoded; toString and toASCIIString;
 * normalize; resolve against other URIs and strings; equals, hashCode and
 * compareTo between URIs that differ in case and escape spelling. Syntax
 * errors print their reason, index and input.
 *
 * Non-ASCII text includes what Unicode normalization (NFC, which
 * toASCIIString applies) changes: decomposed letters, lone combining
 * marks, marks out of canonical order, singletons, Hangul jamo,
 * composition exclusions.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static String pick(String... a) {
        return a[rng.nextInt(a.length)];
    }

    static String esc(String s) {
        if (s == null) {
            return "null";
        }
        StringBuilder b = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c < 0x20 || c > 0x7e) {
                b.append("\\u").append(Integer.toHexString(0x10000 | c).substring(1));
            } else {
                b.append(c);
            }
        }
        return b.append('"').toString();
    }

    static String lone(boolean high) {
        String pair = "😀";
        return high ? pair.substring(0, 1) : pair.substring(1);
    }

    static String chunk() {
        switch (rng.nextInt(16)) {
            case 0:
                return pick("%2F", "%2f", "%41", "%61", "%7E", "%7e", "%C3%A9", "%c3%a9", "%E6%97%A5", "%F0%9F%98%80", "%FF", "%C3", "%80", "%25");
            case 1:
                return pick("%zz", "%4", "%", "%G1");
            case 2:
                return pick("é", "ß", "日", "😀", "Å", "e\u0301", "\u0301", "A\u030A", "\u212B", "\u2126",
                        "\u1100\u1161", "\u1100", "\u1161\u11A8", "\uAC00\u11A8", "q\u0307\u0323", "\u0344",
                        "\u0958", "\uFB2C", "\u1E9B\u0323", "\u0B47\u0B3E");
            case 3:
                return pick(" ", " ", "\t", "\"", "<", "{", "|", "^", "`", "\\");
            case 4:
                return lone(rng.chance(50));
            case 5:
                return pick("[", "]", "@", ":", ";", "=", "&", "+", "$", ",", "!", "*", "'", "(", ")", "~", "_", "-", ".");
            default:
                return pick("a", "b", "x", "Y", "Z", "1", "09", "ab", "Ab", "aB", "x-y", "x.y", "v1");
        }
    }

    static String word(int n) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < n; i++) {
            b.append(chunk());
        }
        return b.toString();
    }

    static String clean(int n) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < n; i++) {
            b.append(rng.chance(85) ? pick("a", "b", "x", "Y", "1", "ab", "x-y", "v2", ".", "-", "_", "~") : chunk());
        }
        return b.toString();
    }

    static String host() {
        switch (rng.nextInt(12)) {
            case 0:
                return pick("127.0.0.1", "1.2.3.4", "255.255.255.255", "256.1.1.1", "01.2.3.4", "1.2.3", "1.2.3.4.5", "0.0.0.0", "1.2.3.04");
            case 1:
                return pick("[::1]", "[::]", "[1:2:3:4:5:6:7:8]", "[fe80::1%25eth0]", "[fe80::1%eth0]", "[::ffff:1.2.3.4]", "[1:2:3:4:5:6:7:8:9]",
                    "[12345::1]", "[::1", "[g::1]", "[1::2::3]", "[::1%]", "[1:2:3:4:5:6:1.2.3.4]");
            case 2:
                return pick("EXAMPLE.com", "example.COM", "a-b.c", "-ab.c", "ab-.c", "a.b.", "1abc.de", "a_b.c", "xn--bcher-kva.ch", "localhost", "");
            case 3:
                return clean(1 + rng.nextInt(3));
            default:
                return pick("example.com", "Example.com", "h", "a.b.c", "x1.y2");
        }
    }

    static String authority() {
        StringBuilder b = new StringBuilder();
        if (rng.chance(25)) {
            b.append(rng.chance(80) ? pick("user", "u:p", "us%65r", "us%45r", "a@b", "x;y") : word(2)).append('@');
        }
        b.append(host());
        if (rng.chance(35)) {
            b.append(':').append(pick("80", "8080", "", "0", "65536", "2147483647", "2147483648", "8a", "-1", "00080"));
        }
        return b.toString();
    }

    static String path() {
        StringBuilder b = new StringBuilder();
        int n = rng.nextInt(5);
        boolean abs = rng.chance(70);
        for (int i = 0; i < n; i++) {
            if (i > 0 || abs) {
                b.append(rng.chance(10) ? "//" : "/");
            }
            b.append(rng.chance(35) ? pick(".", "..", "", "a:b", "...") : clean(1 + rng.nextInt(3)));
        }
        if (rng.chance(15)) {
            b.append('/');
        }
        return b.toString();
    }

    static String uriString() {
        StringBuilder b = new StringBuilder();
        int shape = rng.nextInt(10);
        if (shape < 6) {
            if (rng.chance(80)) {
                b.append(pick("http", "HTTP", "https", "Http", "ftp", "a+b-c.d", "x", "1bad", "ht%74p", "")).append(':');
            }
            if (rng.chance(80)) {
                b.append("//").append(authority());
            }
            b.append(path());
        } else if (shape < 8) {
            b.append(pick("mailto", "urn", "news", "MAILTO", "tel")).append(':').append(rng.chance(90) ? clean(1 + rng.nextInt(4)) : "");
        } else {
            b.append(path());
        }
        if (rng.chance(35)) {
            b.append('?').append(rng.chance(80) ? clean(rng.nextInt(4)) : word(2));
        }
        if (rng.chance(30)) {
            b.append('#').append(rng.chance(80) ? clean(rng.nextInt(3)) : word(2));
        }
        if (rng.chance(5)) {
            b.insert(rng.nextInt(b.length() + 1), chunk());
        }
        return b.toString();
    }

    static URI parse(String s) {
        try {
            return new URI(s);
        } catch (URISyntaxException e) {
            Out.line("  !! URISyntaxException reason=" + esc(e.getReason()) + " index=" + e.getIndex() + " input=" + esc(e.getInput()) + " message=" + esc(e.getMessage()));
            return null;
        } catch (Throwable t) {
            Out.line("  !! " + t.getClass().getName() + ": " + esc(t.getMessage()));
            return null;
        }
    }

    static String describe(URI u) {
        return "scheme=" + esc(u.getScheme()) + " ssp=" + esc(u.getRawSchemeSpecificPart()) + "/" + esc(u.getSchemeSpecificPart())
            + " auth=" + esc(u.getRawAuthority()) + "/" + esc(u.getAuthority()) + " user=" + esc(u.getRawUserInfo()) + "/" + esc(u.getUserInfo())
            + " host=" + esc(u.getHost()) + " port=" + u.getPort() + " path=" + esc(u.getRawPath()) + "/" + esc(u.getPath())
            + " query=" + esc(u.getRawQuery()) + "/" + esc(u.getQuery()) + " frag=" + esc(u.getRawFragment()) + "/" + esc(u.getFragment())
            + " abs=" + u.isAbsolute() + " opaque=" + u.isOpaque() + " str=" + esc(u.toString());
    }

    static void r(String what, java.util.function.Supplier<Object> s) {
        Out.op(what);
        try {
            Object v = s.get();
            Out.val(v instanceof String ? esc((String) v) : v);
        } catch (Throwable t) {
            Out.line("  !! " + t.getClass().getName() + ": " + esc(t.getMessage()));
        }
    }

    /** A spelling of s that a URI should treat as equal or not: case of hex escapes, scheme and host, and of other letters. */
    static String variant(String s) {
        StringBuilder b = new StringBuilder(s);
        for (int i = 0; i < b.length(); i++) {
            char c = b.charAt(i);
            if (rng.chance(30) && c < 128 && Character.isLetter(c)) {
                b.setCharAt(i, Character.isUpperCase(c) ? Character.toLowerCase(c) : Character.toUpperCase(c));
            }
        }
        return b.toString();
    }

    public static void main(String[] args) {
        Rng master = new Rng(Long.parseLong(args[0]));
        int count = Integer.parseInt(args[1]);
        List<URI> made = new ArrayList<>();
        for (int i = 0; i < count; i++) {
            rng = new Rng(master.nextLong());
            String s = uriString();
            Out.op("parse " + i + " " + esc(s));
            URI u = parse(s);
            if (u == null) {
                r("URI.create", () -> URI.create(s).toString());
                continue;
            }
            Out.val(describe(u));
            int ops = 1 + rng.nextInt(4);
            for (int k = 0; k < ops; k++) {
                switch (rng.nextInt(8)) {
                    case 0 -> r("toASCIIString", u::toASCIIString);
                    case 1 -> r("normalize", () -> describe(u.normalize()));
                    case 2 -> {
                        String rel = rng.chance(60) ? path() + (rng.chance(30) ? "?" + clean(2) : "") + (rng.chance(20) ? "#" + clean(1) : "") : uriString();
                        r("resolve " + esc(rel), () -> describe(u.resolve(rel)));
                    }
                    case 3 -> {
                        if (!made.isEmpty()) {
                            URI o = made.get(rng.nextInt(made.size()));
                            r("resolve(URI) " + esc(o.toString()), () -> describe(u.resolve(o)) + " | " + describe(o.resolve(u)));
                        }
                    }
                    case 4, 5 -> {
                        String v = variant(s);
                        r("compare " + esc(v), () -> {
                            URI w = URI.create(v);
                            return u.equals(w) + " " + w.equals(u) + " " + (u.hashCode() == w.hashCode()) + " " + Integer.signum(u.compareTo(w)) + " " + Integer.signum(w.compareTo(u)) + " " + u.hashCode() + " " + w.hashCode();
                        });
                    }
                    case 6 -> {
                        if (!made.isEmpty()) {
                            URI o = made.get(rng.nextInt(made.size()));
                            r("compare(URI) " + esc(o.toString()), () -> u.equals(o) + " " + u.compareTo(o) + " " + o.compareTo(u) + " " + o.hashCode());
                        }
                    }
                    default -> r("hashCode", u::hashCode);
                }
            }
            if (made.size() < 40) {
                made.add(u);
            } else {
                made.set(rng.nextInt(made.size()), u);
            }
        }
        Out.flush();
    }
}
