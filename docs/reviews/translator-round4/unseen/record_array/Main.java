package cases.record_array;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    record R(int[] v){}
    public static void main(String[] args) throws Exception {
        int[] v={9};R a=new R(v);System.out.println(a.equals(new R(v))+":"+a.equals(new R(v.clone()))+":"+(a.hashCode()==v.hashCode()));
    }
}
