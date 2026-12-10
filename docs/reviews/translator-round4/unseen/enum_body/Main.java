package cases.enum_body;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    enum E{A{int n(){return 4;}},B;int n(){return ordinal();}}
    public static void main(String[] args) throws Exception {
        for(E e:E.values())System.out.println(e+":"+e.n()+":"+e.getDeclaringClass().getSimpleName());
    }
}
