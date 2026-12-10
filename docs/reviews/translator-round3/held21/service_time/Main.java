package cases.service_time;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        System.out.println(DateTimeFormatter.ofPattern("uuuu-MM-dd").format(LocalDate.of(0,2,29)));
    }
}
