package cases.sealed_guard;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    sealed interface S permits A,B{}record A(int x) implements S{}record B() implements S{}static int f(S s){return switch(s){case A(int x) when x<0-> -x;case A a->a.x();case B b->0;};}
    public static void main(String[] args) throws Exception {
        System.out.println(f(new A(-3))+f(new A(5)));
    }
}
