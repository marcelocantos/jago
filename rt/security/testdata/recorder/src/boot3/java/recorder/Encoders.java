// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.springframework.security.crypto.argon2.Argon2PasswordEncoder;
import org.springframework.security.crypto.bcrypt.BCrypt;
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

/**
 * Records what the real password encoders do: hashes for fixed salts,
 * hashes with random salts (which the Go encoders must verify), and the
 * result of matches() for right, wrong and malformed input.
 *
 * Arguments: the file of passwords (one per line, as a JSON string
 * literal), the file of stored values to try each against, the file to
 * write (the libraries log to standard output), and optionally the file
 * of pairs (a password and a variant of it, two literals per line: each
 * encoder hashes the first and is asked to match the second) and the
 * file of hashes the Go encoders made (encoder, password and hash, three
 * literals per line: Spring is asked to verify each, with the password
 * and with a wrong one).
 */
@SuppressWarnings("deprecation")
public class Encoders {
    private static PrintStream out;

    public static void main(String[] args) throws Exception {
        out = new PrintStream(new java.io.FileOutputStream(args[2]), true, "UTF-8");
        List<String> passwords = readLiterals(args[0]);
        List<String> stored = readLiterals(args[1]);

        String[] salts = { "$2a$04$abcdefghijklmnopqrstuu", "$2b$05$CCCCCCCCCCCCCCCCCCCCC.", "$2y$06$DCq7YPn5Rq63x1Lad4cll.",
                "$2a$10$N9qo8uLOickgx2ZMRZoMye", "$2$04$abcdefghijklmnopqrstuu", "$2x$04$abcdefghijklmnopqrstuu",
                "$2a$03$abcdefghijklmnopqrstuu", "$2a$4$abcdefghijklmnopqrstuu", "$2a$04$abcdefghijklmnopqrstu",
                "$2a$32$abcdefghijklmnopqrstuu", "garbage" };
        for (String p : passwords) {
            for (String salt : salts) {
                emit("hashpw", "BCrypt", p, salt, attempt(() -> BCrypt.hashpw(p, salt)));
            }
        }

        Map<String, PasswordEncoder> encoders = new LinkedHashMap<>();
        encoders.put("bcrypt", new BCryptPasswordEncoder());
        encoders.put("bcrypt(4)", new BCryptPasswordEncoder(4));
        encoders.put("bcrypt($2B,5)", new BCryptPasswordEncoder(BCryptVersion.$2B, 5));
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

        List<String[]> made = new ArrayList<>();
        for (Map.Entry<String, PasswordEncoder> e : encoders.entrySet()) {
            for (String p : passwords) {
                String hash = attempt(() -> e.getValue().encode(p));
                emit("encode", e.getKey(), p, null, hash);
                if (!hash.startsWith("error: ")) {
                    made.add(new String[] { e.getKey(), p, hash });
                }
            }
        }
        // Each hash just made, against its own password and a wrong one.
        for (String[] m : made) {
            PasswordEncoder enc = encoders.get(m[0]);
            emit("matches", m[0], m[1], m[2], attempt(() -> String.valueOf(enc.matches(m[1], m[2]))));
            emit("matches", m[0], m[1] + "x", m[2], attempt(() -> String.valueOf(enc.matches(m[1] + "x", m[2]))));
            emit("upgrade", m[0], null, m[2], attempt(() -> String.valueOf(enc.upgradeEncoding(m[2]))));
        }
        // Every encoder against the committed stored values (hashes made
        // elsewhere, prefixed values, malformed values).
        for (Map.Entry<String, PasswordEncoder> e : encoders.entrySet()) {
            for (String s : stored) {
                for (String p : new String[] { "password", "admin", "" }) {
                    emit("matches", e.getKey(), p, s, attempt(() -> String.valueOf(e.getValue().matches(p, s))));
                }
                emit("upgrade", e.getKey(), null, s, attempt(() -> String.valueOf(e.getValue().upgradeEncoding(s))));
            }
        }
        // The delegating encoder reads hashes made by each of the others.
        PasswordEncoder delegating = encoders.get("delegating");
        String[][] ids = { { "bcrypt", "bcrypt" }, { "bcrypt(4)", "bcrypt" }, { "noop", "noop" },
                { "pbkdf2(v5_8)", "pbkdf2@SpringSecurity_v5_8" }, { "pbkdf2(v5_5)", "pbkdf2" },
                { "scrypt(v5_8)", "scrypt@SpringSecurity_v5_8" }, { "scrypt(v4_1)", "scrypt" },
                { "argon2(v5_8)", "argon2@SpringSecurity_v5_8" }, { "argon2(v5_2)", "argon2" }, { "sha256", "sha256" },
                { "MD5", "MD5" }, { "SHA-1", "SHA-1" }, { "SHA-256", "SHA-256" }, { "MD4", "MD4" },
                { "ldap", "ldap" } };
        for (String[] m : made) {
            for (String[] id : ids) {
                if (id[0].equals(m[0])) {
                    String prefixed = "{" + id[1] + "}" + m[2];
                    emit("matches", "delegating", m[1], prefixed, attempt(() -> String.valueOf(delegating.matches(m[1], prefixed))));
                    emit("matches", "delegating", m[1] + "x", prefixed, attempt(() -> String.valueOf(delegating.matches(m[1] + "x", prefixed))));
                    emit("upgrade", "delegating", null, prefixed, attempt(() -> String.valueOf(delegating.upgradeEncoding(prefixed))));
                }
            }
        }
        // Each pair: the hash of a password against a variant of it (one
        // byte past BCrypt's 72, a NUL and what follows it, another
        // normalisation form of the same text).
        if (args.length > 3) {
            for (String line : Files.readAllLines(Paths.get(args[3]), StandardCharsets.UTF_8)) {
                List<String> pair = splitLiterals(line);
                if (pair.size() != 2) {
                    continue;
                }
                for (Map.Entry<String, PasswordEncoder> e : encoders.entrySet()) {
                    String hash = attempt(() -> e.getValue().encode(pair.get(0)));
                    if (hash.startsWith("error: ")) {
                        continue;
                    }
                    emit("matches", e.getKey(), pair.get(1), hash, attempt(() -> String.valueOf(e.getValue().matches(pair.get(1), hash))));
                }
            }
        }
        // Hashes the Go encoders made: Spring must accept each with its
        // password and refuse it with a wrong one.
        if (args.length > 4 && Files.exists(Paths.get(args[4]))) {
            for (String line : Files.readAllLines(Paths.get(args[4]), StandardCharsets.UTF_8)) {
                List<String> f = splitLiterals(line);
                if (f.size() != 3) {
                    continue;
                }
                PasswordEncoder enc = encoders.get(f.get(0));
                String p = f.get(1), h = f.get(2);
                emit("go-matches", f.get(0), p, h, attempt(() -> String.valueOf(enc.matches(p, h))));
                emit("go-matches", f.get(0), p + "x", h, attempt(() -> String.valueOf(enc.matches(p + "x", h))));
            }
        }
        // Null arguments.
        for (Map.Entry<String, PasswordEncoder> e : encoders.entrySet()) {
            emit("matches-null-raw", e.getKey(), null, "x", attempt(() -> String.valueOf(e.getValue().matches(null, "x"))));
            emit("matches-null-stored", e.getKey(), "x", null, attempt(() -> String.valueOf(e.getValue().matches("x", null))));
            emit("encode-null", e.getKey(), null, null, attempt(() -> String.valueOf(e.getValue().encode(null))));
        }
    }

    interface Call {
        String run() throws Exception;
    }

    private static String attempt(Call c) {
        try {
            return c.run();
        } catch (Throwable t) {
            return "error: " + t.getClass().getName() + ": " + t.getMessage();
        }
    }

    private static List<String> readLiterals(String path) throws Exception {
        List<String> out = new ArrayList<>();
        for (String line : Files.readAllLines(Paths.get(path), StandardCharsets.UTF_8)) {
            if (line.isEmpty() || line.startsWith("#")) {
                continue;
            }
            out.add(unquote(line));
        }
        return out;
    }

    /** Splits a line of space- or tab-separated JSON string literals. */
    private static List<String> splitLiterals(String line) {
        List<String> out = new ArrayList<>();
        if (line.isEmpty() || line.startsWith("#")) {
            return out;
        }
        int i = 0;
        while (i < line.length()) {
            if (line.charAt(i) != '"') {
                i++;
                continue;
            }
            int j = i + 1;
            while (j < line.length() && line.charAt(j) != '"') {
                j += line.charAt(j) == '\\' ? 2 : 1;
            }
            out.add(unquote(line.substring(i, j + 1)));
            i = j + 1;
        }
        return out;
    }

    /** Reads a JSON string literal: the committed inputs are written as such so any character can be given. */
    private static String unquote(String s) {
        StringBuilder b = new StringBuilder();
        for (int i = 1; i < s.length() - 1; i++) {
            char c = s.charAt(i);
            if (c != '\\') {
                b.append(c);
                continue;
            }
            c = s.charAt(++i);
            switch (c) {
            case 'n': b.append('\n'); break;
            case 'r': b.append('\r'); break;
            case '0': b.append('\0'); break;
            case 't': b.append('\t'); break;
            case 'u': b.append((char) Integer.parseInt(s.substring(i + 1, i + 5), 16)); i += 4; break;
            default: b.append(c);
            }
        }
        return b.toString();
    }

    private static String quote(String s) {
        if (s == null) {
            return "null";
        }
        StringBuilder b = new StringBuilder("\"");
        for (char c : s.toCharArray()) {
            if (c == '"' || c == '\\') {
                b.append('\\').append(c);
            } else if (c < 0x20 || c > 0x7e) {
                b.append(String.format("\\u%04x", (int) c));
            } else {
                b.append(c);
            }
        }
        return b.append('"').toString();
    }

    private static void emit(String op, String encoder, String password, String stored, String result) {
        out.println("{\"op\":" + quote(op) + ",\"encoder\":" + quote(encoder) + ",\"password\":" + quote(password)
                + ",\"stored\":" + quote(stored) + ",\"result\":" + quote(result) + "}");
    }
}
