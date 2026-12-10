package cases.inner_capture;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    int v=9;int f(int k){class L {int n(){return v+k;}}return new L().n();}
    public static void main(String[] args) throws Exception {
        System.out.println(new Main().f(4));
    }
}
