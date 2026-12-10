package cases.regex_start_named;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Matcher m=Pattern.compile("(?<word>x)?a").matcher("a");m.find();System.out.println(m.start("word"));
    }
}
