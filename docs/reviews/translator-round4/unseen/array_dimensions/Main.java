package cases.array_dimensions;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    int x; static int s=9; static int[] arr={4};
    static int[] a(){System.out.print("a");return null;}
    static Main obj(){System.out.print("o");return null;}
    static int v(){System.out.print("v");return 3;} static int i(){System.out.print("i");return 0;}
    static int reset(){arr=new int[]{7}; return 5;} void f(int ignored){} static void call(int x,int y){System.out.println(x+y);}
    public String toString(){System.out.print("s");return "!";}
    public static void main(String[] args) throws Exception {
        try { System.out.println(new int[-i()-1][v()].length); } catch (NegativeArraySizeException e) { System.out.println(e.getMessage()); }
    }
}
