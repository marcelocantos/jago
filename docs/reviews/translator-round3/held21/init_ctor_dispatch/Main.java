package cases.init_ctor_dispatch;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static class B {B(){f();} void f(){}} static class C extends B {int x=7; void f(){System.out.println(x);}}
    public static void main(String[] args) throws Exception {
        new C().f();
    }
}
