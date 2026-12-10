package cases.regex_region;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Matcher m=Pattern.compile("^.$").matcher("a😀b");System.out.println(m.region(2,3).matches());
    }
}
