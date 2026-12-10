package cases.boundary_lock;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object o=new java.util.concurrent.locks.ReentrantLock(); System.out.println(o.toString().contains("["));
    }
}
