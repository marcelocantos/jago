package cases.init_error_twice;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class B {static int v=fail(); static int fail(){throw new IllegalStateException("broken");}}
    public static void main(String[] args) throws Exception {
        for(int i=0;i<2;i++){try{System.out.println(B.v);}catch(Throwable t){System.out.println(t+"|"+t.getCause());}}
    }
}
