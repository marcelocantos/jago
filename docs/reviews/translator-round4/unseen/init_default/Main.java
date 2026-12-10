package cases.init_default;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static int log(String s){System.out.print(s);return 1;} interface X{int v=log("x");default void f(){}} interface Y extends X{int w=log("y");} static class A{static int n=log("a");} static class B extends A implements Y{static int z=log("b");}
    public static void main(String[] args) throws Exception {
        new B();
    }
}
