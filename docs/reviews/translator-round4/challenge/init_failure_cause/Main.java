package cases.init_failure_cause;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static class B{static int i=bad();static int bad(){throw new AssertionError("bad");}}
    public static void main(String[] args) throws Exception {
        for(int i=0;i<2;i++)try{System.out.println(B.i);}catch(Throwable t){Throwable c=t.getCause();System.out.println(c==null?"null":c.toString());}
    }
}
