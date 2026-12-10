package cases.recent_flex;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static class B {int v; B(int v){this.v=v;}}static class C extends B{C(int n){int abs=Math.abs(n);System.out.print(n);super(abs);}}
    public static void main(String[] args) throws Exception {
        System.out.println(new C(-3).v);
    }
}
