package cases.regex_quote;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        String s="x\\Ey\\Qz";System.out.println(Pattern.quote(s));System.out.println(Pattern.matches(Pattern.quote(s),s));
    }
}
