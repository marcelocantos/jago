package cases.string_repeat;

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
        System.out.println("x\u0000".repeat(2).length());
    }
}
