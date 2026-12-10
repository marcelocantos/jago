"""Exercise each D83 entry through an erased object, a reference and a collection, plus a direct control."""
from pathlib import Path
import re
import sys

root,out=map(Path,sys.argv[1:3])
sources={
"java.io.StringWriter":"new java.io.StringWriter()",
"java.lang.ScopedValue":"ScopedValue.newInstance()",
"java.lang.StackTraceElement":'new StackTraceElement("C","m","C.java",1)',
"java.lang.Thread":'new Thread("r4")',
"java.math.MathContext":"new java.math.MathContext(4)",
"java.security.SecureRandom":"new java.security.SecureRandom()",
"java.time.Clock":"Clock.fixed(Instant.EPOCH,ZoneOffset.UTC)",
"java.time.zone.ZoneRules":"ZoneOffset.UTC.getRules()",
"java.util.Properties":"new Properties()",
"java.util.concurrent.CompletableFuture":"new CompletableFuture<Object>()",
"java.util.concurrent.CountDownLatch":"new CountDownLatch(1)",
"java.util.concurrent.ForkJoinPool":"ForkJoinPool.commonPool()",
"java.util.concurrent.FutureTask":'new FutureTask<Object>(()->"ok")',
"java.util.concurrent.Semaphore":"new Semaphore(2)",
"java.util.concurrent.atomic.AtomicLongArray":"new java.util.concurrent.atomic.AtomicLongArray(2)",
"java.util.concurrent.locks.ReentrantLock":"new java.util.concurrent.locks.ReentrantLock()",
"java.util.concurrent.locks.ReentrantReadWriteLock":"new java.util.concurrent.locks.ReentrantReadWriteLock()",
"java.util.concurrent.locks.ReentrantReadWriteLock$ReadLock":"new java.util.concurrent.locks.ReentrantReadWriteLock().readLock()",
"java.util.concurrent.locks.ReentrantReadWriteLock$WriteLock":"new java.util.concurrent.locks.ReentrantReadWriteLock().writeLock()"}
members=re.findall(r'"([^"]+)#(\w+)":\s+true', (root/"rt/java/denied_overrides.go").read_text())
assert len(members)==26
for owner,method in members:
    release=25 if owner.endswith(".ScopedValue") else 21
    expr=sources[owner]
    for route in ("direct","object","reference","collection"):
        name=owner.split(".")[-1].replace("$","_").lower()+"_"+method.lower()+"_"+route
        path=out/("deny"+str(release))/name/"Main.java"
        path.parent.mkdir(parents=True,exist_ok=True)
        # A stable success marker after the member suffices to distinguish acceptance from refusal.
        invoke=method+("(b)" if method=="equals" else "()")
        if route=="reference":
            call="java.util.function.Supplier<Object> call="+("()->a.equals(b)" if method=="equals" else "a::"+method)+"; Object value=call.get();"
            if method=="equals":call="java.util.function.Predicate<Object> call=a::equals; Object value=call.test(b);"
        elif route=="collection":
            call="Object value=List.of(a)."+(method+"(List.of(b))" if method=="equals" else method+"()")+";"
        else:
            call="Object value=a."+invoke+";"
        path.write_text(f"""package cases.{name};
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {{
    public static void main(String[] args) {{
        {"var" if route=="direct" else "Object"} a={expr};
        Object b={expr};
        System.out.println("begin");
        {call}
        System.out.println(value == null ? "null" : "returned");
    }}
}}
""")
