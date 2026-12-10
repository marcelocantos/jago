package cases.regex_appendtail;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Matcher m=Pattern.compile("a").matcher("aba");StringBuilder b=new StringBuilder();m.find();m.appendReplacement(b,"*");m.appendTail(b);m.appendTail(b);System.out.println(b);
    }
}
