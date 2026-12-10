package cases.string_surrogate_index;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        String s=new String(new char[]{0xd800,0xdc00,0xd800});System.out.println(s.indexOf((int)0xdc00)+":"+s.lastIndexOf((int)0xd800));
    }
}
