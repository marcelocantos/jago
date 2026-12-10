package cases.var1_polluted;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        List raw=List.of(3);try{System.out.println(String.join("-",raw));}catch(ClassCastException e){System.out.println("cast");}
    }
}
