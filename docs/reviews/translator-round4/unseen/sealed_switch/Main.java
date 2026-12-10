package cases.sealed_switch;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    sealed interface I permits A,B{}static final class A implements I{}static final class B implements I{}
    public static void main(String[] args) throws Exception {
        for(I x:List.of(new A(),new B()))System.out.println(switch(x){case A a->2;case B b->4;});
    }
}
