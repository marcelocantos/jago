package cases.catch_assert;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try{throw new AssertionError(7);}catch(Error x){System.out.println(x+" "+x.getCause());}
    }
}
