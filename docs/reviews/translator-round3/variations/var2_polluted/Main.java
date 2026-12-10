package cases.var2_polluted;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        List raw=new ArrayList(List.of("a",3));try{Collections.sort(raw);}catch(ClassCastException e){System.out.println("cast");}
    }
}
