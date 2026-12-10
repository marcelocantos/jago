package cases.array_empty_clone;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object a=new int[0];System.out.println(a==((int[])a).clone());
    }
}
