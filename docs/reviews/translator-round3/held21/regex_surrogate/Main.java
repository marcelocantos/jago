package cases.regex_surrogate;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        String s="\ud83d\ude00"; Matcher m=Pattern.compile("(?=.)").matcher(s);while(m.find())System.out.println(m.start());
    }
}
