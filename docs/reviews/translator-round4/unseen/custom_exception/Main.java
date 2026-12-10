package cases.custom_exception;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class E extends RuntimeException { E(Throwable t){super(t);} }
    public static void main(String[] args) throws Exception {
        try{throw new E(new IllegalStateException("why"));}catch(RuntimeException e){System.out.println(e.getMessage()+"|"+e.getCause()+"|"+e);}
    }
}
