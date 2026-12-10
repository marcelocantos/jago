package cases.sync_scheduled;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var s=Executors.newSingleThreadScheduledExecutor();try{System.out.println(s.getClass().getName());}finally{s.shutdown();}
    }
}
