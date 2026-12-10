package cases.regex_find_i;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Matcher m=Pattern.compile(".").matcher("a😀b");System.out.println(m.find(2)+":"+m.start()+":"+(int)m.group().charAt(0));
    }
}
