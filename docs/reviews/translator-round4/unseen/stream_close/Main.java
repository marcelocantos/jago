package cases.stream_close;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Stream<Integer> s=Stream.of(2).onClose(()->{throw new IllegalStateException("a");}).onClose(()->{throw new IllegalArgumentException("b");});try{s.close();}catch(Exception e){System.out.println(e+":"+Arrays.toString(e.getSuppressed()));}
    }
}
