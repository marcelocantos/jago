package cases.regex_backtrack_perf;

import java.util.regex.*;

public class Main {
    public static void main(String[] args) {
        // 1. Classic backtracking with moderate length (18 a's -> quick on JVM, detects exponential blowup or bugs)
        Pattern p1 = Pattern.compile("(a+)+b");
        System.out.println("p1 match=" + p1.matcher("aaaaaaaaaaaaaaaaaab").matches());
        System.out.println("p1 nomatch=" + p1.matcher("aaaaaaaaaaaaaaaaaac").matches());

        // 2. Zero-width matching loops: (a*)* must NOT infinite loop!
        Matcher m2 = Pattern.compile("(a*)*").matcher("aaa");
        StringBuilder sb = new StringBuilder();
        int count = 0;
        while (m2.find() && count < 10) {
            sb.append("[").append(m2.start()).append("..").append(m2.end()).append(":").append(m2.group()).append("]");
            count++;
        }
        System.out.println("zero-width=" + sb + " count=" + count);

        // 3. Optional empty group repeated: (?:a?)+b
        System.out.println("opt-loop=" + Pattern.compile("(?:a?)+b").matcher("aaaaaaaaaac").matches());

        // 4. Nested zero-width inside non-matching group: (a*)*b on 12 a's + c
        System.out.println("p4 nomatch=" + Pattern.compile("(a*)*b").matcher("aaaaaaaaaaaac").matches());
    }
}
