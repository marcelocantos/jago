package cases.recent_match;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
record R(int x,int y){}
    public static void main(String[] args) throws Exception {
        for(Object x:new Object[]{new R(3,5),null,"s"})System.out.println(switch(x){case R(_,int n) when n>4->n;case String _->2;case null,default->-1;});
    }
}
