package cases.inner_capture;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    int x=4; class R{int x=7;IntSupplier get(){int y=3;return ()->Main.this.x+x+y;}}
    public static void main(String[] args) throws Exception {
        Main m=new Main();System.out.println(m.new R().get().getAsInt());
    }
}
