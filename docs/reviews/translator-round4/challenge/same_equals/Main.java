package cases.same_equals;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
public boolean equals(Object o){System.out.print("called");return this==o;}
    public static void main(String[] args) throws Exception {
        Main x=new Main();System.out.println(Objects.equals(x,x));
    }
}
