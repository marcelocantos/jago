package cases.decimal_negative_scale;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static double v=1.0000000000000002;
    public static void main(String[] args) throws Exception {
        System.out.println(new BigDecimal("-1499").setScale(-2,RoundingMode.FLOOR).toPlainString());
    }
}
