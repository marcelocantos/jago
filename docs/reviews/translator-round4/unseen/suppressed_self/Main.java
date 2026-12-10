package cases.suppressed_self;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Exception e=new Exception("x");try{e.addSuppressed(e);}catch(Exception x){System.out.println(x+"|"+(x.getCause()==e));}
    }
}
