package cases.stack_deep;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static int count(int n){return n==0?0:1+count(n-1);}
    public static void main(String[] args) throws Exception {
        try { System.out.println(count(60000)); } catch(StackOverflowError e){System.out.println("overflow");}
    }
}
