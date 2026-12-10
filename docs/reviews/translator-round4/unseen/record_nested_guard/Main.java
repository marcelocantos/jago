package cases.record_nested_guard;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    record R(Object x){}
    public static void main(String[] args) throws Exception {
        for(Object o:new Object[]{null,new R(new R(3)),new R(null),7}) System.out.println(switch(o){case null->-1;case R(R(Integer n)) when n>2->n.intValue();case R r->0;default->8;});
    }
}
