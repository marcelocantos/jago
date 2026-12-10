package cases.eval_unbox_arg;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int side(){System.out.print("later");return 1;} static void f(int a,int b){}
    public static void main(String[] args) throws Exception {
        Integer i=null; try{f(i,side());}catch(NullPointerException e){System.out.println("early");}
    }
}
