package cases.cause_once;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Exception e=new Exception("x");e.initCause(null);try{e.initCause(new Exception("y"));}catch(Exception x){System.out.println(x+"|"+x.getCause());}
    }
}
