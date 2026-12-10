package cases.init_static_read;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class A{static final int k=7;static int n=mark();static int mark(){System.out.print("A");return 8;}}static class B extends A{static int z=mark();}
    public static void main(String[] args) throws Exception {
        System.out.println(B.k+":"+B.n);
    }
}
