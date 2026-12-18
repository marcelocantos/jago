import java.net.*;
import java.io.*;
import java.nio.charset.StandardCharsets;

/** Probe for java.net.URI on the JVM: reads probe lines, prints what each does (see diff.sh). */
public class U {
    static String esc(String s) {
        if (s == null) return "null";
        StringBuilder b = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c < 0x20 || c > 0x7e) b.append("\\u").append(Integer.toHexString(0x10000 | c).substring(1));
            else b.append(c);
        }
        return b.append('"').toString();
    }
    static String unesc(String s) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '\\' && i + 1 < s.length() && s.charAt(i+1) == 'U') { b.append((char) Integer.parseInt(s.substring(i+2, i+6), 16)); i += 5; }
            else b.append(c);
        }
        return b.toString();
    }
    static String describe(URI u) {
        return "scheme=" + esc(u.getScheme()) + " ssp=" + esc(u.getRawSchemeSpecificPart()) + "/" + esc(u.getSchemeSpecificPart())
            + " auth=" + esc(u.getRawAuthority()) + "/" + esc(u.getAuthority()) + " user=" + esc(u.getRawUserInfo()) + "/" + esc(u.getUserInfo())
            + " host=" + esc(u.getHost()) + " port=" + u.getPort() + " path=" + esc(u.getRawPath()) + "/" + esc(u.getPath())
            + " query=" + esc(u.getRawQuery()) + "/" + esc(u.getQuery()) + " frag=" + esc(u.getRawFragment()) + "/" + esc(u.getFragment())
            + " abs=" + u.isAbsolute() + " opaque=" + u.isOpaque() + " str=" + esc(u.toString());
    }
    static URI parse(String s) {
        try { return new URI(s); } catch (URISyntaxException e) {
            System.out.println("  !! URISyntaxException reason=" + esc(e.getReason()) + " index=" + e.getIndex() + " input=" + esc(e.getInput()) + " message=" + esc(e.getMessage()));
            return null;
        } catch (Throwable t) { System.out.println("  !! " + t.getClass().getName() + ": " + esc(t.getMessage())); return null; }
    }
    static void r(String what, java.util.function.Supplier<Object> s) {
        try { Object v = s.get(); System.out.println("  " + what + " " + (v instanceof String ? esc((String) v) : v)); }
        catch (Throwable t) { System.out.println("  " + what + " !! " + t.getClass().getName() + ": " + esc(t.getMessage())); }
    }
    public static void main(String[] a) throws Exception {
        BufferedReader rd = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        String line;
        while ((line = rd.readLine()) != null) {
            if (line.isEmpty() || line.startsWith("#")) continue;
            String[] f = line.split("\t", -1);
            String op = f[0];
            String s = unesc(f[1]);
            System.out.println("== " + op + " " + esc(s) + (f.length > 2 ? " " + esc(unesc(f[2])) : ""));
            URI u = parse(s);
            if (u == null) continue;
            switch (op) {
                case "p" -> {
                    System.out.println("  " + describe(u));
                    r("ascii", u::toASCIIString);
                    r("hash", u::hashCode);
                }
                case "n" -> r("normalize", () -> describe(u.normalize()));
                case "r" -> r("resolve", () -> describe(u.resolve(unesc(f[2]))));
                case "c" -> {
                    URI w = parse(unesc(f[2]));
                    if (w != null) r("compare", () -> new StringBuilder().append(u.equals(w)).append(" ").append(w.equals(u)).append(" ").append(u.compareTo(w)).append(" ").append(w.compareTo(u)).append(" ").append(u.hashCode()).append(" ").append(w.hashCode()));
                }
                case "rr" -> {
                    URI w = parse(unesc(f[2]));
                    if (w != null) r("resolve", () -> describe(u.resolve(w)));
                }
                default -> System.out.println("  ?? op");
            }
        }
    }
}
