package cases.anonymous_capture;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static java.util.function.IntSupplier f(int n){return new java.util.function.IntSupplier(){int x=n;public int getAsInt(){return ++x;}};}
    public static void main(String[] args) throws Exception {
        var s=f(8);System.out.println(s.getAsInt()+":"+s.getAsInt());
    }
}
