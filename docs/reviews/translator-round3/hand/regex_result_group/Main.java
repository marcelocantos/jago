package cases.regex_result_group;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        System.out.println(Pattern.compile("(?<!x).").matcher("😀𐐀").replaceAll(r->"["+r.group()+"]"));
    }
}
