package cases.duplicate;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try{Stream.of("ab","ac").collect(Collectors.toMap(s->s.charAt(0),s->s));}catch(Exception e){System.out.println(e);}
    }
}
