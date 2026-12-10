package cases.regex_reset;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Matcher m=Pattern.compile(".").matcher("abc").region(1,2);m.find();m.reset();m.find();System.out.println(m.group()+":"+m.start());
    }
}
