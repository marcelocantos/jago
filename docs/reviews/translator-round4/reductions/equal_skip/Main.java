package cases.equal_skip;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
public boolean equals(Object o){throw new IllegalStateException("called");}
    public static void main(String[] args) throws Exception {
        Main a=new Main();System.out.println(Objects.equals(a,a));
    }
}
