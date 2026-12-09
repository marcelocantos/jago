package cases.go_names;

import java.util.function.Function;

public class Main {
    static class Thing {
        int type = 1;
        String func = "f";
        int range;
        int len;
        String string = "s";
        boolean nil;
        int var;
        int map = 5;
        int chan = 6;
        int java = 7;
        int Self = 8;
        int this_ = 9;

        int len() {
            return len + 1;
        }

        String string() {
            return string + "!";
        }

        int type(int type) {
            return this.type + type;
        }

        int go(int defer) {
            int select = defer * 2;
            int fallthrough = select + 1;
            return fallthrough;
        }

        int make(int new_, int append) {
            return new_ + append + map + chan;
        }
    }

    static int error(int nil) {
        return nil + 1;
    }

    static int init() {
        return 42;
    }

    static int print(int int32, int int64, int uint16, int float64, int bool, int any, int string, int byte_, int rune) {
        return int32 + int64 + uint16 + float64 + bool + any + string + byte_ + rune;
    }

    interface Cap {
        int cap(int cap);
    }

    public static void main(String[] args) {
        Thing t = new Thing();
        t.range = 3;
        t.len = 4;
        t.nil = true;
        t.var = t.type + t.range;
        System.out.println(t.type + t.func + t.range + t.len + t.string + t.nil + t.var + t.map + t.chan + t.java + t.Self + t.this_);
        System.out.println(t.len() + " " + t.string() + " " + t.type(10) + " " + t.go(5) + " " + t.make(1, 2));
        int len = 3;
        int cap = 4;
        int copy = len + cap;
        int panic = copy * 2;
        int recover = panic - 1;
        boolean true_ = true;
        String string = "str";
        int nil = 0;
        int java = 1;
        int math = 2;
        int th = 3;
        int iota = 4;
        int func = 5;
        int type = 6;
        int range = 7;
        int map = 8;
        int interface_ = 9;
        long int64 = 10;
        int append = 11;
        int close = 12;
        int delete = 13;
        int max = Math.max(len, cap);
        int min = Math.min(len, cap);
        System.out.println(len + cap + copy + panic + recover + string + nil + java + math + th + iota + func + type + range + map + interface_ + int64 + append + close + delete + max + min + " " + true_);
        System.out.println(error(1) + init() + print(1, 2, 3, 4, 5, 6, 7, 8, 9));
        Cap c = cap2 -> cap2 * 2;
        Function<Integer, Integer> make = new_ -> new_ + 1;
        System.out.println(c.cap(21) + make.apply(1));
        for (int go = 0; go < 2; go++) {
            int defer = go;
            System.out.print(defer);
        }
        System.out.println();
        String $dollar = "d";
        int _under = 1;
        int üñí = 2;
        System.out.println($dollar + _under + üñí);
    }
}
