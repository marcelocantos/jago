import java.util.regex.*;
import java.io.*;
import java.nio.charset.StandardCharsets;

public class P {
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
    static String groups(Matcher m) {
        StringBuilder b = new StringBuilder();
        b.append(m.start()).append('-').append(m.end()).append(' ').append(esc(m.group()));
        for (int g = 1; g <= m.groupCount(); g++) b.append(" | ").append(g).append(':').append(m.start(g)).append('-').append(m.end(g)).append(' ').append(esc(m.group(g)));
        return b.toString();
    }
    public static void main(String[] a) throws Exception {
        BufferedReader r = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        String line;
        while ((line = r.readLine()) != null) {
            if (line.isEmpty() || line.startsWith("#")) continue;
            String[] f = line.split("\t", -1);
            int fl = Integer.parseInt(f[0]);
            String re = unesc(f[1]);
            String in = f.length > 2 ? unesc(f[2]) : "";
            System.out.println("== " + esc(re) + " flags=" + fl + " on " + esc(in));
            Pattern p;
            try { p = Pattern.compile(re, fl); } catch (PatternSyntaxException e) {
                System.out.println("  !! " + esc(e.getDescription()) + " index=" + e.getIndex()); continue;
            } catch (Throwable t) { System.out.println("  !! " + t); continue; }
            Matcher m = p.matcher(in);
            boolean ok = m.matches();
            System.out.println("  matches " + ok + (ok ? " " + groups(m) : "") + " hitEnd=" + m.hitEnd() + " requireEnd=" + (ok ? m.requireEnd() : "-"));
            m = p.matcher(in);
            ok = m.lookingAt();
            System.out.println("  lookingAt " + ok + (ok ? " " + groups(m) : "") + " hitEnd=" + m.hitEnd() + " requireEnd=" + (ok ? m.requireEnd() : "-"));
            m = p.matcher(in);
            StringBuilder b = new StringBuilder(); int n = 0;
            while (m.find() && n++ < 40) { b.append('{').append(groups(m)).append("}"); if (m.hitEnd()) b.append("h"); if (m.requireEnd()) b.append("r"); }
            System.out.println("  find " + b + " hitEnd=" + m.hitEnd());
        }
    }
}
