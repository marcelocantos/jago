package cases.regex_basic;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.regex.PatternSyntaxException;

public class Main {
    static String all(String regex, String input) {
        Matcher m = Pattern.compile(regex).matcher(input);
        List<String> out = new ArrayList<>();
        while (m.find()) {
            out.add(m.start() + "-" + m.end() + ":" + m.group());
        }
        return out.toString();
    }

    static String groups(String regex, String input) {
        Matcher m = Pattern.compile(regex).matcher(input);
        if (!m.find()) {
            return "no match";
        }
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i <= m.groupCount(); i++) {
            sb.append('[').append(m.group(i)).append('@').append(m.start(i)).append(']');
        }
        return sb.toString();
    }

    public static void main(String[] args) {
        System.out.println(all("\\d+", "a1b22c333"));
        System.out.println(all("a*", "baaac"));
        System.out.println(all("a|ab", "abab"));
        System.out.println(all("(a|ab)(c|bcd)", "abcd"));
        System.out.println(all("x*?y", "xxyxy"));
        System.out.println(all("\\bfoo\\b", "foo food a foo."));
        System.out.println(all("[a-c&&[^b]]+", "abcabc"));
        System.out.println(all("[a-d[m-p]]+", "abxmnoq"));
        System.out.println(all("(?i)hello", "Hello HELLO hELLo"));
        System.out.println(all("^\\w+", "one\ntwo"));
        System.out.println(all("(?m)^\\w+$", "one\ntwo\r\nthree"));
        System.out.println(all(".+", "line1\nline2"));
        System.out.println(all("(?s).+", "line1\nline2"));
        System.out.println(all("a++a", "aaa"));
        System.out.println(all("a+a", "aaa"));
        System.out.println(all("(?>a+)b", "aaab aac"));
        System.out.println(all("foo(?=bar)", "foobar foobaz"));
        System.out.println(all("foo(?!bar)", "foobar foobaz"));
        System.out.println(all("(?<=\\$)\\d+", "$10 20 $30"));
        System.out.println(all("(?<!\\$)\\b\\d+", "$10 20 $30"));
        System.out.println(all("(\\w)\\1", "aabbcd"));
        System.out.println(all("(?<q>['\"]).*?\\k<q>", "say 'hi' and \"bye\""));
        System.out.println(all("\\p{Upper}\\p{Lower}+", "Hello World foo"));
        System.out.println(all("\\p{L}+", "héllo wörld 123"));
        System.out.println(all("[\\p{Punct}&&[^.]]", "a.b,c!d"));
        System.out.println(all("\\s+", "a  b\t\nc"));
        System.out.println(all("a{2,3}", "aaaaaaa"));
        System.out.println(all("a{2,3}?", "aaaaaaa"));
        System.out.println(all("(ab)*", "ababx"));
        System.out.println(all("\\Qa.b\\E", "a.b axb"));
        System.out.println(all("[^\\d\\s]+", "ab 12 cd"));
        System.out.println(all("\\u0041\\x42\\103", "ABC"));
        System.out.println(all("colou?r", "color colour"));
        System.out.println(all("", "ab"));
        System.out.println(all("$", "ab\n"));
        System.out.println(all("\\z", "ab\n"));
        System.out.println(all("\\Z", "ab\n"));
        System.out.println(all("(?x) a \\s b # comment", "a b"));
        System.out.println(all("😀+", "a😀😀b"));
        System.out.println(groups("(\\d{4})-(\\d{2})-(\\d{2})", "on 2024-03-15."));
        System.out.println(groups("(a)|(b)", "b"));
        System.out.println(groups("(a(b)?)+", "aba"));
        System.out.println(groups("(?<year>\\d{4})(?:-(?<month>\\d\\d))?", "2024"));
        System.out.println(groups("^(.*?)(\\d+)$", "abc123"));
        System.out.println(groups("^(.*)(\\d+)$", "abc123"));
        Matcher named = Pattern.compile("(?<key>\\w+)=(?<value>[^;]*)").matcher("a=1;bb=22;c=");
        while (named.find()) {
            System.out.print(named.group("key") + "->" + named.group("value") + "@" + named.start("value") + " ");
        }
        System.out.println();
        System.out.println(Pattern.matches("[a-z]+\\d", "abc1") + " " + Pattern.matches("[a-z]+", "abc1") + " " + "abc1".matches("\\w+") + " " + Pattern.compile("b").matcher("abc").lookingAt() + " " + Pattern.compile("a").matcher("abc").lookingAt());
        System.out.println("a1b22c".replaceAll("\\d+", "#") + " " + "a1b22c".replaceFirst("\\d+", "#") + " " + "John Smith".replaceAll("(\\w+) (\\w+)", "$2, $1") + " " + "x".replaceAll("x", "\\$") + " " + "aaa".replaceAll("a*", "X") + " " + "abc".replaceAll("", "-"));
        System.out.println("2024-03-15".replaceAll("(?<y>\\d+)-(?<m>\\d+)-(?<d>\\d+)", "${d}/${m}/${y}") + " " + Matcher.quoteReplacement("$1\\") + " " + Pattern.quote("a.b") + " " + "a.b".matches(Pattern.quote("a.b")));
        System.out.println(Arrays.toString("a, b,c ,d".split("\\s*,\\s*")) + Arrays.toString("a1b2c3".split("\\d")) + Arrays.toString("a1b2c3".split("\\d", 2)) + Arrays.toString("a1b2c3".split("\\d", -1)) + Arrays.toString("abc".split("")) + Arrays.toString(",a,,b,,".split(",")) + Arrays.toString(" a b ".split(" ")) + Arrays.toString("".split(",")) + Arrays.toString("x".split("x")) + Arrays.toString("a|b".split("\\|")) + Arrays.toString("a.b".split(".")) + Arrays.toString("boo:and:foo".split("o", 0)) + Arrays.toString("boo:and:foo".split("o", -1)));
        System.out.println(Arrays.toString(Pattern.compile("(?=[A-Z])").split("camelCaseString")) + Arrays.toString(Pattern.compile(",").split("a,b,c", 2)));
        Pattern ci = Pattern.compile("straße|élan", Pattern.CASE_INSENSITIVE | Pattern.UNICODE_CASE);
        System.out.println(ci.matcher("STRASSE ÉLAN Élan").find() + " " + all("(?iu)élan", "ÉLAN Élan") + " " + all("(?i)élan", "ÉLAN élan") + " " + ci.flags() + " " + ci.pattern());
        Matcher m = Pattern.compile("(\\d)(\\d)?").matcher("1a23");
        StringBuilder sb = new StringBuilder();
        while (m.find()) {
            m.appendReplacement(sb, m.group(2) == null ? "<$1>" : "<$2$1>");
        }
        m.appendTail(sb);
        System.out.println(sb + " " + m.reset().find() + " " + m.group() + " " + m.find(2) + " " + m.group() + " " + m.hitEnd());
        Matcher region = Pattern.compile("\\d+").matcher("12 345 6789");
        region.region(3, 6);
        System.out.println(region.find() + " " + region.group() + " " + region.find() + " " + region.matches());
        System.out.println(Pattern.compile("a").matcher("xax").replaceAll(r -> r.group().toUpperCase() + r.start()));
        try {
            Pattern.compile("a").matcher("b").group();
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        try {
            Matcher g = Pattern.compile("(a)").matcher("a");
            g.find();
            g.group(2);
        } catch (IndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            Matcher g = Pattern.compile("(a)").matcher("a");
            g.find();
            g.group("nope");
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
        for (String bad : new String[] {"(", "[a", "*a", "a{2", "a**", "(?<n>a)(?<n>b)", "\\", "(?<=a+)b", "\\p{Foo}", "a)", "[z-a]", "\\k<x>"}) {
            try {
                Pattern.compile(bad);
                System.out.println("compiled " + bad);
            } catch (PatternSyntaxException e) {
                System.out.println(e.getDescription() + " @" + e.getIndex() + " | " + e.getMessage().replace("\n", "\\n"));
            }
        }
        try {
            "a".replaceAll("a", "$2");
        } catch (IndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(all("(a+)+$", "aaaaaaaaaaaaaaaaaaaaaaaa!") + all("^(?:[a-z0-9._%+-]+)@(?:[a-z0-9.-]+)\\.[a-z]{2,}$", "user.name+tag@example.co.uk") + all("\\b(\\w+)\\s+\\1\\b", "the the quick quick fox"));
    }
}
