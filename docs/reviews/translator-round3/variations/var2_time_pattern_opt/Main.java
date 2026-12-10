package cases.var2_time_pattern_opt;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        System.out.println(DateTimeFormatter.ofPattern("ww-Y").format(LocalDate.of(2000,2,29)));
    }
}
