package cases.match_exception;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
record R(int x){public int x(){throw new IllegalStateException("bad");}}
    public static void main(String[] args) throws Exception {
        try{System.out.println(new R(1) instanceof R(int x) && x>0);}catch(Throwable t){System.out.println(t+"|"+t.getCause());}
    }
}
