package cases.regex_hitend;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        for(String p:List.of("a","a$","a+","a.*b")){Matcher m=Pattern.compile(p).matcher("a");System.out.println(m.find()+":"+m.hitEnd());}
    }
}
