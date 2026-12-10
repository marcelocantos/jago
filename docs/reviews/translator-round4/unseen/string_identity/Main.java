package cases.string_identity;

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
        System.out.println((Object)new String("z") == (Object)"z");
    }
}
