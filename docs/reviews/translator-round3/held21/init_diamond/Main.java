package cases.init_diamond;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface A {int X=mark(1);default int a(){return 1;}} interface B extends A {int Y=mark(2);default int b(){return 2;}} static class C implements A,B {static int Z=mark(3);} static int mark(int n){System.out.print(n);return n;}
    public static void main(String[] args) throws Exception {
        System.out.println(C.Z);
    }
}
