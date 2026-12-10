// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package diff;

import java.io.BufferedReader;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.lang.reflect.Field;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import org.springframework.http.server.PathContainer;
import org.springframework.security.crypto.argon2.Argon2PasswordEncoder;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder.BCryptVersion;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.LdapShaPasswordEncoder;
import org.springframework.security.crypto.password.Md4PasswordEncoder;
import org.springframework.security.crypto.password.MessageDigestPasswordEncoder;
import org.springframework.security.crypto.password.NoOpPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.crypto.password.Pbkdf2PasswordEncoder;
import org.springframework.security.crypto.password.StandardPasswordEncoder;
import org.springframework.security.crypto.scrypt.SCryptPasswordEncoder;
import org.springframework.util.AntPathMatcher;
import org.springframework.web.util.pattern.PathPattern;
import org.springframework.web.util.pattern.PathPatternParser;

/**
 * The JVM side of rt/security's differential generators
 * (pathdiff_test.go, encdiff_test.go): it reads queries, one per line,
 * each a tab-separated list of Java string literals whose first is the
 * operation, asks real Spring, and writes one Java string literal per
 * query, in order. Arguments: the query file and the answer file.
 *
 *   pp PATTERN PATH       PathPatternParser.defaultInstance.parse(PATTERN)
 *                         .matches(PathContainer.parsePath(PATH))
 *   ppcount PATTERN PATH  as pp, and the charAt calls java.util.regex
 *                         makes on each regex element's segment
 *   ant PATTERN PATH      new AntPathMatcher().match(PATTERN, PATH)
 *   antcount PATTERN PATH as ant, and the most charAt calls of a segment
 *   match ENCODER RAW STORED  ENCODER.matches(RAW, STORED)
 *   encode ENCODER RAW        ENCODER.encode(RAW)
 *
 * An answer is "true", "false", the encoded value, "perror: CLASS" (the
 * pattern does not parse) or "error: CLASS: MESSAGE"; the count
 * operations append " charAt=N".
 */
@SuppressWarnings("deprecation")
public class Diff {
    static final Map<String, PasswordEncoder> encoders = new LinkedHashMap<>();
    static {
        encoders.put("bcrypt", new BCryptPasswordEncoder());
        encoders.put("bcrypt(4)", new BCryptPasswordEncoder(4));
        encoders.put("bcrypt($2B,4)", new BCryptPasswordEncoder(BCryptVersion.$2B, 4));
        encoders.put("bcrypt($2Y,4)", new BCryptPasswordEncoder(BCryptVersion.$2Y, 4));
        encoders.put("delegating", PasswordEncoderFactories.createDelegatingPasswordEncoder());
        encoders.put("noop", NoOpPasswordEncoder.getInstance());
        encoders.put("pbkdf2(v5_8)", Pbkdf2PasswordEncoder.defaultsForSpringSecurity_v5_8());
        encoders.put("pbkdf2(v5_5)", Pbkdf2PasswordEncoder.defaultsForSpringSecurity_v5_5());
        encoders.put("scrypt(v5_8)", SCryptPasswordEncoder.defaultsForSpringSecurity_v5_8());
        encoders.put("scrypt(v4_1)", SCryptPasswordEncoder.defaultsForSpringSecurity_v4_1());
        encoders.put("argon2(v5_8)", Argon2PasswordEncoder.defaultsForSpringSecurity_v5_8());
        encoders.put("argon2(v5_2)", Argon2PasswordEncoder.defaultsForSpringSecurity_v5_2());
        encoders.put("sha256", new StandardPasswordEncoder());
        encoders.put("MD5", new MessageDigestPasswordEncoder("MD5"));
        encoders.put("SHA-1", new MessageDigestPasswordEncoder("SHA-1"));
        encoders.put("SHA-256", new MessageDigestPasswordEncoder("SHA-256"));
        encoders.put("MD4", new Md4PasswordEncoder());
        encoders.put("ldap", new LdapShaPasswordEncoder());
    }

    public static void main(String[] args) throws Exception {
        PrintStream real = System.out;
        // The libraries log to standard output; answers go to the file.
        try (BufferedReader in = new BufferedReader(new InputStreamReader(new FileInputStream(args[0]), StandardCharsets.UTF_8));
             PrintStream out = new PrintStream(new FileOutputStream(args[1]), false, "UTF-8")) {
            String line;
            while ((line = in.readLine()) != null) {
                List<String> f = new ArrayList<>();
                for (String part : line.split("\t", -1)) {
                    f.add(Literal.parse(part));
                }
                out.println(Literal.quote(answer(f)));
            }
        }
        real.flush();
    }

    interface Call {
        String run() throws Throwable;
    }

    static String attempt(Call c) {
        try {
            return c.run();
        } catch (Throwable t) {
            return "error: " + t.getClass().getName() + ": " + t.getMessage();
        }
    }

    static String answer(List<String> f) {
        switch (f.get(0)) {
        case "pp":
        case "ppcount": {
            PathPattern p;
            try {
                p = PathPatternParser.defaultInstance.parse(f.get(1));
            } catch (Throwable t) {
                return "perror: " + t.getClass().getName();
            }
            String r = attempt(() -> String.valueOf(p.matches(PathContainer.parsePath(f.get(2)))));
            if (f.get(0).equals("ppcount")) {
                r += " charAt=" + ppCount(p, f.get(2));
            }
            return r;
        }
        case "ant":
        case "antcount": {
            String r = attempt(() -> String.valueOf(new AntPathMatcher().match(f.get(1), f.get(2))));
            if (f.get(0).equals("antcount")) {
                r += " charAt=" + antCount(f.get(1), f.get(2));
            }
            return r;
        }
        case "match": {
            PasswordEncoder e = encoders.get(f.get(1));
            return attempt(() -> String.valueOf(e.matches(f.get(2), f.get(3))));
        }
        case "encode": {
            PasswordEncoder e = encoders.get(f.get(1));
            return attempt(() -> e.encode(f.get(2)));
        }
        }
        return "error: unknown operation " + f.get(0);
    }

    /** A CharSequence that counts charAt, as MaxAttemptsCharSequence does, without a limit. */
    static final class Counting implements CharSequence {
        final String s;
        final long[] n;
        Counting(String s, long[] n) { this.s = s; this.n = n; }
        public int length() { return s.length(); }
        public char charAt(int i) { n[0]++; return s.charAt(i); }
        public CharSequence subSequence(int a, int b) { return new Counting(s.substring(a, b), n); }
        public String toString() { return s; }
    }

    static long count(Pattern p, String text) {
        long[] n = { 0 };
        Matcher m = p.matcher(new Counting(text, n));
        m.matches();
        return n[0];
    }

    /** The most charAt calls java.util.regex makes for one regex element of the pattern on its segment. */
    static long ppCount(PathPattern p, String path) {
        try {
            List<String> segs = new ArrayList<>();
            for (PathContainer.Element e : PathContainer.parsePath(path).elements()) {
                if (e instanceof PathContainer.PathSegment s) {
                    segs.add(s.valueToMatch());
                }
            }
            List<Pattern> regexes = new ArrayList<>();
            Field head = PathPattern.class.getDeclaredField("head");
            head.setAccessible(true);
            for (Object el = head.get(p); el != null; el = field(el, "next")) {
                for (String name : new String[] { "pattern", "constraintPattern" }) {
                    Object v = fieldOrNull(el, name);
                    if (v instanceof Pattern rp) {
                        regexes.add(rp);
                    }
                }
            }
            long most = 0;
            for (Pattern rp : regexes) {
                for (String s : segs) {
                    most = Math.max(most, count(rp, s));
                }
            }
            return most;
        } catch (Throwable t) {
            return -1;
        }
    }

    /** The most charAt calls of the regex AntPathMatcher builds for a pattern segment, on any path segment. */
    static long antCount(String pattern, String path) {
        try {
            long most = 0;
            Class<?> c = Class.forName("org.springframework.util.AntPathMatcher$AntPathStringMatcher");
            java.lang.reflect.Constructor<?> k = c.getDeclaredConstructor(String.class, String.class, boolean.class);
            k.setAccessible(true);
            for (String ps : pattern.split("/")) {
                if (ps.isEmpty() || ps.equals("**")) {
                    continue;
                }
                Object m = k.newInstance(ps, "/", true);
                Object v = fieldOrNull(m, "pattern");
                if (!(v instanceof Pattern rp)) {
                    continue;
                }
                for (String s : path.split("/")) {
                    most = Math.max(most, count(rp, s));
                }
            }
            return most;
        } catch (Throwable t) {
            return -1;
        }
    }

    static Object field(Object o, String name) throws Exception {
        for (Class<?> c = o.getClass(); c != null; c = c.getSuperclass()) {
            try {
                Field f = c.getDeclaredField(name);
                f.setAccessible(true);
                return f.get(o);
            } catch (NoSuchFieldException e) {
                // the superclass
            }
        }
        throw new NoSuchFieldException(name);
    }

    static Object fieldOrNull(Object o, String name) {
        try {
            return field(o, name);
        } catch (Exception e) {
            return null;
        }
    }
}
