package cases.finally_nested;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static int f(){try{try{return 3;}finally{System.out.print("i");}}finally{System.out.print("o");}}
    public static void main(String[] args) throws Exception {
        System.out.println(f());
    }
}
