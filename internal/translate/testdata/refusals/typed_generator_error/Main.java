package cases.typed_generator_error;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        List l=List.of(1);IntFunction gen=String[]::new;try{Object a=l.toArray(gen);System.out.println(a.getClass().getName());}catch(Exception e){System.out.println(e);}
    }
}
