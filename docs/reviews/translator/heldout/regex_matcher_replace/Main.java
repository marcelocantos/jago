package cases.regex_matcher_replace;

import java.util.regex.*;

public class Main {
    public static void main(String[] args) {
        Pattern p = Pattern.compile("(?<k>[a-z]+)=(?<v>\\d+)");
        String text = "xx a=10 b=20 c=30 yy";
        Matcher m = p.matcher(text);

        System.out.println("matches=" + m.matches() + " lookingAt=" + m.lookingAt());
        m.reset();
        System.out.println("groupCount=" + m.groupCount());
        while (m.find()) {
            System.out.println("hit: " + m.start() + "-" + m.end()
                + " g1=" + m.group(1) + "(" + m.start(1) + "-" + m.end(1) + ")"
                + " g2=" + m.group(2) + " k=" + m.group("k") + " v=" + m.group("v"));
        }

        // find(int start)
        System.out.println("find(8)=" + m.find(8) + " grp=" + m.group());

        // region & transparent bounds
        Matcher rm = Pattern.compile("(?<=a=)\\d+").matcher("a=123");
        rm.region(2, 5);
        rm.useTransparentBounds(false);
        System.out.println("opaque region=" + rm.find());
        rm.reset();
        rm.region(2, 5);
        rm.useTransparentBounds(true);
        System.out.println("transparent region=" + rm.find() + " grp=" + rm.group());

        // appendReplacement & appendTail
        Matcher am = p.matcher(text);
        StringBuilder sb = new StringBuilder();
        while (am.find()) {
            int doubled = Integer.parseInt(am.group("v")) * 2;
            am.appendReplacement(sb, "$1:" + doubled);
        }
        am.appendTail(sb);
        System.out.println("appendRep=" + sb);

        // replaceAll & replaceFirst with $1, ${name}, \$, \\, quoteReplacement
        System.out.println("repAll=" + p.matcher(text).replaceAll("${k}->\\$$2\\\\"));
        System.out.println("repFirst=" + p.matcher(text).replaceFirst("[$1=$2]"));
        System.out.println("quoteRep=" + p.matcher("a=1").replaceAll(Matcher.quoteReplacement("$1\\$2")));
    }
}
