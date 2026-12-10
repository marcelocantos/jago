package cases.default_static;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface I{static int n(){return 4;}default int f(){return n();}}static class S implements I{public int f(){return 2+I.super.f();}}
    public static void main(String[] args) throws Exception {
        System.out.println(new S().f());
    }
}
