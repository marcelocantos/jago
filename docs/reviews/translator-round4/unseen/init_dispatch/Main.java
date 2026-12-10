package cases.init_dispatch;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class A{A(){f();} void f(){}} static class B extends A{String s="ok";{f();}void f(){System.out.println(s);}}
    public static void main(String[] args) throws Exception {
        new B();
    }
}
