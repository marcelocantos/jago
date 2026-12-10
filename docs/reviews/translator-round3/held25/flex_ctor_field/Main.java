package cases.flex_ctor_field;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static class B{B(){f();}void f(){}}static class C extends B{int x;C(int v){x=v;super();}void f(){System.out.println(x);}}
    public static void main(String[] args) throws Exception {
        new C(7);
    }
}
