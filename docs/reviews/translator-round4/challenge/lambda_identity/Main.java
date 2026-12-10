package cases.lambda_identity;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static Supplier<Integer> make(int x){return ()->x;}
    public static void main(String[] args) throws Exception {
        Supplier<Integer> a=make(2),b=make(3);System.out.println((a==b)+":"+a.get()+":"+b.get());
    }
}
