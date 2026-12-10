package cases.finally_yield;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(switch(args.length){default->{try{yield 1;}finally{System.out.print("F");}}});
    }
}
