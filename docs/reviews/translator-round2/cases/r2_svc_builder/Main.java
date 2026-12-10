package cases.r2_svc_builder;

/** StringBuilder edits an application would do while assembling a line. */
public class Main {
    public static void main(String[] args) {
        StringBuilder sb = new StringBuilder("hello");
        sb.append(' ').append(3).append(true).insert(0, "X").delete(1, 3).reverse();
        System.out.println(sb);
        sb.setLength(0);
        for (int i = 0; i < 20; i++) {
            sb.append(i).append(',');
        }
        System.out.println(sb.substring(0, 8) + " " + sb.length());
        System.out.println(new StringBuilder().append((String) null));
    }
}
