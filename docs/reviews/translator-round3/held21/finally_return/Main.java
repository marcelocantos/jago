package cases.finally_return;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int f(){int x=1;try{return x++;}finally{System.out.print(x);}}
    public static void main(String[] args) throws Exception {
        System.out.println(f());
    }
}
