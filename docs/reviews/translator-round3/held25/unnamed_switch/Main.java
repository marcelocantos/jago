package cases.unnamed_switch;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    record P(Object x){}
    public static void main(String[] args) throws Exception {
        Object o=new P("s");System.out.println(switch(o){case P(String _)->3;default->7;});
    }
}
