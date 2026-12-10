package cases.reflect_dynamic;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=Object.class.getMethod("toString"); System.out.println(m.invoke(new CountDownLatch(1)));
    }
}
