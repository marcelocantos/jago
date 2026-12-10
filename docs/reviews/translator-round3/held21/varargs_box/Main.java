package cases.varargs_box;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int f(Object x){return 1;} static int f(int... x){return x.length+2;}
    public static void main(String[] args) throws Exception {
        System.out.println(f(3)+":"+f(3,4)+":"+f(new int[0]));
    }
}
