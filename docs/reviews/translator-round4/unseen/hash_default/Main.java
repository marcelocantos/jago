package cases.hash_default;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object o=new Main();System.out.println(o.toString().equals(o.getClass().getName()+"@"+Integer.toHexString(o.hashCode())));
    }
}
