package cases.var2_clinit_order;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int m(int n){System.out.print(n);return n;} interface A{int X=m(1);default int f(){return X;}} interface B extends A{int Y=m(2);default int g(){return Y;}} static class C implements B{static int Z=m(3);}
    public static void main(String[] args) throws Exception {
        System.out.println(C.Z);
    }
}
