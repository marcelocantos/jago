package cases.record_nan;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    record R(double x,float y){}
    public static void main(String[] args) throws Exception {
        R a=new R(Double.NaN,-0f),b=new R(Double.NaN,+0f);System.out.println(a.equals(b)+":"+a.hashCode()+":"+a);
    }
}
