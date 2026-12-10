package cases.app_hashclass;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
public int hashCode(){return 42;}
    public static void main(String[] args) throws Exception {
        System.out.println(new Main().toString().equals(Main.class.getName()+"@2a"));
    }
}
