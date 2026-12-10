package cases.anonymous_super;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class A{final int n; A(int n){this.n=n;} int get(){return n;}}
    public static void main(String[] args) throws Exception {
        A a=new A(7){int get(){return super.get()*3;}};System.out.println(a.get());
    }
}
