package cases.string_surrogate;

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
        System.out.println(new StringBuilder().append((char)0xdfff).append((char)0xd800).reverse().codePointAt(0));
    }
}
