package cases.flex_ctor_order;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static class B{B(int n){System.out.print(n);}}static class C extends B{C(int n){int m=n*2;System.out.print(m+1);super(m);}}
    public static void main(String[] args) throws Exception {
        new C(3);
    }
}
