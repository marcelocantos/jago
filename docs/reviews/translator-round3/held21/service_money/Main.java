package cases.service_money;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        var x=new BigDecimal("1.005").multiply(new BigDecimal("3"));System.out.println(String.format("%s",x.setScale(2,RoundingMode.HALF_EVEN)));
    }
}
