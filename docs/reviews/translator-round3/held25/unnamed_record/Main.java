package cases.unnamed_record;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    record R(int x,int y){}
    public static void main(String[] args) throws Exception {
        Object o=new R(7,4);if(o instanceof R(_,int y))System.out.println(y);
    }
}
