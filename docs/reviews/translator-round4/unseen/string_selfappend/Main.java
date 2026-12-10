package cases.string_selfappend;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static StringBuilder b=new StringBuilder("abc");
    public static void main(String[] args) throws Exception {
        System.out.println(new StringBuilder("abc").append(new StringBuilder("abc"),1,3).reverse());
    }
}
