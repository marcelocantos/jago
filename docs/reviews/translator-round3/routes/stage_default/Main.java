package cases.stage_default;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static CompletionStage<Integer> f(CompletionStage<Integer> s){return s.thenApply(x->x+1);}
    public static void main(String[] args) throws Exception {
        System.out.println(f(CompletableFuture.completedFuture(3)).toCompletableFuture().join());
    }
}
