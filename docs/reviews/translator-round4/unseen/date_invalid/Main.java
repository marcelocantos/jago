package cases.date_invalid;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try{LocalDate.parse("2023-02-29");}catch(DateTimeParseException e){System.out.println(e.getErrorIndex()+":"+e.getMessage());}
    }
}
