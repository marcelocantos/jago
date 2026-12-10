package cases.string_utf8;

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
        System.out.println(Arrays.toString(new String(new char[]{0xd800,65}).getBytes(java.nio.charset.StandardCharsets.UTF_8)));
    }
}
