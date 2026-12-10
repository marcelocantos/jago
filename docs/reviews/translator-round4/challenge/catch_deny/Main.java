package cases.catch_deny;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try{Object x=new CountDownLatch(1);System.out.println("value="+x);}catch(Throwable e){System.out.println("caught:"+e);}
    }
}
