package cases.stringbuilder;

public class Main {
    public static void main(String[] args) {
        StringBuilder sb = new StringBuilder();
        sb.append("a").append(1).append('c').append(2.5).append(true).append(10L).append(1.5f).append((Object) null).append((String) null);
        System.out.println(sb + " " + sb.length());
        sb.insert(0, "start-").insert(3, 42).insert(sb.length(), '!');
        System.out.println(sb);
        sb.setLength(5);
        System.out.println(sb + "|" + sb.length());
        sb.setCharAt(0, 'S');
        sb.deleteCharAt(1);
        System.out.println(sb);
        sb.replace(1, 3, "XYZ");
        System.out.println(sb);
        sb.delete(0, 2);
        System.out.println(sb + " " + sb.charAt(0) + " " + sb.indexOf("Z") + " " + sb.lastIndexOf("Q"));
        sb.reverse();
        System.out.println(sb);
        System.out.println(sb.substring(1) + " " + sb.substring(0, 2) + " " + sb.isEmpty());
        StringBuilder other = new StringBuilder("init");
        other.append(sb).append(new char[] {'x', 'y'}).append("0123456", 2, 4);
        System.out.println(other);
        System.out.println(other.toString().equals("init" + sb + "xy23"));
        System.out.println(other.equals(other) + " " + other.equals(new StringBuilder(other)));
        System.out.println(other.compareTo(new StringBuilder("init")) > 0);
        StringBuilder loop = new StringBuilder();
        for (int i = 0; i < 5; i++) {
            if (loop.length() > 0) {
                loop.append(", ");
            }
            loop.append(i * i);
        }
        System.out.println(loop);
        String s = new StringBuilder().append("x").append(1 + 2).append("y").toString();
        System.out.println(s);
        StringBuilder cap = new StringBuilder(64);
        cap.append(Integer.MIN_VALUE).append(' ').append(Long.MAX_VALUE).append(' ').append(Double.MIN_VALUE).append(' ').append(Float.MAX_VALUE);
        System.out.println(cap);
        cap.setLength(0);
        cap.append(1e7).append(' ').append(1.0E-5).append(' ').append(123456789.0).append(' ').append(0.001).append(' ').append(100.0f).append(' ').append(1.0e10f);
        System.out.println(cap);
        try {
            sb.charAt(99);
        } catch (IndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            sb.insert(99, "x");
        } catch (IndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            sb.deleteCharAt(-1);
        } catch (IndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        StringBuffer buf = new StringBuffer("buf");
        buf.append(1).reverse();
        System.out.println(buf);
        CharSequence cs = other;
        System.out.println(cs.length() + " " + cs.charAt(1) + " " + cs.toString().length());
    }
}
