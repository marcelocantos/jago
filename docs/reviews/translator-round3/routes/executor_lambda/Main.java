package cases.executor_lambda;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static Executor make(){return r->r.run();}
    public static void main(String[] args) throws Exception {
        make().execute(()->System.out.println("ran"));
    }
}
