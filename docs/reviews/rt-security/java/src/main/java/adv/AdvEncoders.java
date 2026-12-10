package adv;

import java.io.PrintWriter;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.function.Supplier;

import org.springframework.security.crypto.argon2.Argon2PasswordEncoder;
import org.springframework.security.crypto.bcrypt.BCrypt;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.LdapShaPasswordEncoder;
import org.springframework.security.crypto.password.MessageDigestPasswordEncoder;
import org.springframework.security.crypto.password.NoOpPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.crypto.password.Pbkdf2PasswordEncoder;
import org.springframework.security.crypto.password.StandardPasswordEncoder;
import org.springframework.security.crypto.scrypt.SCryptPasswordEncoder;

/**
 * Adversarial password-encoder differential oracle:
 * Tests >72-byte passwords (ASCII and multi-byte UTF-8), NUL bytes, non-ASCII,
 * BCrypt revisions ($2a/$2b/$2y/$2x/$2) & strengths, malformed hashes, and
 * cross-verifies Go-generated hashes passed in on stdin/file if provided.
 */
@SuppressWarnings("deprecation")
public class AdvEncoders {
    private static String attempt(Supplier<String> f) {
        try {
            return f.get();
        } catch (Throwable t) {
            return "error: " + t.getClass().getName() + ": " + t.getMessage();
        }
    }

    private static String jsonStr(String s) {
        if (s == null) return "null";
        StringBuilder sb = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            switch (c) {
            case '"': sb.append("\\\""); break;
            case '\\': sb.append("\\\\"); break;
            case '\b': sb.append("\\b"); break;
            case '\f': sb.append("\\f"); break;
            case '\n': sb.append("\\n"); break;
            case '\r': sb.append("\\r"); break;
            case '\t': sb.append("\\t"); break;
            default:
                if (c < 0x20 || c == 0x7f) {
                    sb.append(String.format("\\u%04x", (int) c));
                } else {
                    sb.append(c);
                }
            }
        }
        sb.append('"');
        return sb.toString();
    }

    private static void emit(PrintWriter out, String op, String encoder, String pw, String stored, String result) {
        out.println("{\"op\":" + jsonStr(op) + ",\"encoder\":" + jsonStr(encoder)
                + ",\"password\":" + jsonStr(pw) + ",\"stored\":" + jsonStr(stored)
                + ",\"result\":" + jsonStr(result) + "}");
    }

    public static void main(String[] args) throws Exception {
        Path outPath = Path.of(args[0]);
        Path goHashesPath = args.length > 1 ? Path.of(args[1]) : null;

        Map<String, PasswordEncoder> encoders = new LinkedHashMap<>();
        encoders.put("bcrypt", new BCryptPasswordEncoder());
        encoders.put("bcrypt($2a,4)", new BCryptPasswordEncoder(BCryptPasswordEncoder.BCryptVersion.$2A, 4));
        encoders.put("bcrypt($2b,5)", new BCryptPasswordEncoder(BCryptPasswordEncoder.BCryptVersion.$2B, 5));
        encoders.put("bcrypt($2y,6)", new BCryptPasswordEncoder(BCryptPasswordEncoder.BCryptVersion.$2Y, 6));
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
        encoders.put("SHA-256", new MessageDigestPasswordEncoder("SHA-256"));
        encoders.put("ldap", new LdapShaPasswordEncoder());

        String p71 = "a".repeat(71);
        String p72 = "a".repeat(72);
        String p73 = "a".repeat(72) + "Z";
        String p73diff = "a".repeat(71) + "bZ";
        String p100 = "0123456789".repeat(10);
        String utf8_72bytes = "é".repeat(36); // 36 chars, 72 UTF-8 bytes
        String utf8_74bytes = "é".repeat(37); // 37 chars, 74 UTF-8 bytes
        String utf8_74diff = "é".repeat(36) + "ü"; // same first 72 bytes, diff tail
        String nul1 = "abc\u0000def";
        String nul2 = "abc\u0000xyz";
        String nulPrefix = "abc";
        String emoji = "päss🔑密码\u00ff\u0080";
        String empty = "";

        String[] passwords = {
            empty, "secret", p71, p72, p73, p100, utf8_72bytes, utf8_74bytes, nul1, emoji
        };

        try (PrintWriter out = new PrintWriter(Files.newBufferedWriter(outPath, StandardCharsets.UTF_8))) {
            // 1. Encode each adversarial password with every encoder and test matches with right, wrong, and boundary variants.
            for (Map.Entry<String, PasswordEncoder> e : encoders.entrySet()) {
                String name = e.getKey();
                PasswordEncoder enc = e.getValue();
                for (String pw : passwords) {
                    String encoded = attempt(() -> enc.encode(pw));
                    emit(out, "encode", name, pw, null, encoded);
                    if (!encoded.startsWith("error: ")) {
                        emit(out, "matches", name, pw, encoded, attempt(() -> String.valueOf(enc.matches(pw, encoded))));
                        emit(out, "matches", name, pw + "x", encoded, attempt(() -> String.valueOf(enc.matches(pw + "x", encoded))));
                        if (pw.equals(p72)) {
                            // Does matching 73-byte password with same 72-byte prefix match?
                            emit(out, "matches", name, p73, encoded, attempt(() -> String.valueOf(enc.matches(p73, encoded))));
                            emit(out, "matches", name, p73diff, encoded, attempt(() -> String.valueOf(enc.matches(p73diff, encoded))));
                            emit(out, "matches", name, p71, encoded, attempt(() -> String.valueOf(enc.matches(p71, encoded))));
                        }
                        if (pw.equals(utf8_72bytes)) {
                            emit(out, "matches", name, utf8_74bytes, encoded, attempt(() -> String.valueOf(enc.matches(utf8_74bytes, encoded))));
                            emit(out, "matches", name, utf8_74diff, encoded, attempt(() -> String.valueOf(enc.matches(utf8_74diff, encoded))));
                        }
                        if (pw.equals(nul1)) {
                            // NUL truncation check: does abc\0xyz or abc match hash of abc\0def?
                            emit(out, "matches", name, nul2, encoded, attempt(() -> String.valueOf(enc.matches(nul2, encoded))));
                            emit(out, "matches", name, nulPrefix, encoded, attempt(() -> String.valueOf(enc.matches(nulPrefix, encoded))));
                        }
                    }
                }
            }

            // 2. BCrypt fixed-salt hashpw & checkpw across $2a, $2b, $2y, $2x, $2 with non-ASCII, NUL, 72-byte boundary
            String[] fixedSalts = {
                "$2a$04$abcdefghijklmnopqrstuu",
                "$2b$04$abcdefghijklmnopqrstuu",
                "$2y$04$abcdefghijklmnopqrstuu",
                "$2x$04$abcdefghijklmnopqrstuu",
                "$2$04$abcdefghijklmnopqrstuu",
            };
            String[] bcryptPws = { empty, "secret", p72, p73, utf8_72bytes, utf8_74bytes, nul1, emoji, "\u00a3\u00a3\u00a3" };
            for (String salt : fixedSalts) {
                for (String pw : bcryptPws) {
                    String h = attempt(() -> BCrypt.hashpw(pw, salt));
                    emit(out, "hashpw", "bcrypt", pw, salt, h);
                    if (!h.startsWith("error: ")) {
                        emit(out, "checkpw", "bcrypt", pw, h, attempt(() -> String.valueOf(BCrypt.checkpw(pw, h))));
                        if (pw.equals(nul1)) {
                            emit(out, "checkpw", "bcrypt", nul2, h, attempt(() -> String.valueOf(BCrypt.checkpw(nul2, h))));
                            emit(out, "checkpw", "bcrypt", nulPrefix, h, attempt(() -> String.valueOf(BCrypt.checkpw(nulPrefix, h))));
                        }
                        if (pw.equals(p72)) {
                            emit(out, "checkpw", "bcrypt", p73, h, attempt(() -> String.valueOf(BCrypt.checkpw(p73, h))));
                        }
                    }
                }
            }

            // 3. Cross-check Go-generated hashes if supplied (format: encoder\tpassword_hex\thash)
            if (goHashesPath != null && Files.exists(goHashesPath)) {
                for (String line : Files.readAllLines(goHashesPath, StandardCharsets.UTF_8)) {
                    if (line.isBlank()) continue;
                    String[] parts = line.split("\t", 3);
                    String name = parts[0];
                    String pw = new String(java.util.HexFormat.of().parseHex(parts[1]), StandardCharsets.UTF_8);
                    String hash = parts[2];
                    PasswordEncoder enc = encoders.get(name);
                    String w = pw.isEmpty() ? "!" : ("!" + pw.substring(1));
                    final String wrong = w.equals(pw) ? ("X" + pw.substring(1)) : w;
                    emit(out, "spring-matches-go", name, pw, hash, attempt(() -> String.valueOf(enc.matches(pw, hash))));
                    emit(out, "spring-matches-go-wrong", name, wrong, hash, attempt(() -> String.valueOf(enc.matches(wrong, hash))));
                }
            }
        }
    }
}
