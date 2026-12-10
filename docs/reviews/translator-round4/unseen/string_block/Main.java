package cases.string_block;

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
        System.out.println("""
                      a\s
                      b\
                      c
                      """.replace("\n","|"));
    }
}
