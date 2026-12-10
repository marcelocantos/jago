package cases.future_reference;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var pool=Executors.newSingleThreadExecutor();try{var f=pool.submit(()->"ok");f.get();Object view=f;System.out.print("begin");Supplier<String> s=view::toString;String text=s.get();System.out.println(text.contains("Completed normally"));}finally{pool.shutdown();}
    }
}
