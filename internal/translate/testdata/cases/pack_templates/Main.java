package cases.pack_templates;

import fakepack.Ledger;
import fakepack.LedgerException;
import fakepack.RowFn;
import fakepack.Template;
import java.util.List;

public class Main {
    static int calls = 0;

    static int next() {
        return ++calls;
    }

    static class Upper extends Template {
        final int times;

        Upper(String prefix, int times) {
            super(prefix);
            this.times = times;
        }

        @Override
        protected String transform(String input) {
            return input.toUpperCase().repeat(times);
        }
    }

    static class Loud extends Upper {
        Loud() {
            super("loud", 2);
        }

        @Override
        protected String suffix() {
            return "!" + super.suffix();
        }
    }

    static class AppFailure extends LedgerException {
        final String detail;

        AppFailure(String detail) {
            super("app failure: " + detail, 99);
            this.detail = detail;
        }
    }

    record Row(String key, int n) {
    }

    public static void main(String[] args) {
        Ledger l = new Ledger("main");
        System.out.println(l.name() + " " + Ledger.VERSION + " " + Ledger.DEFAULT.name() + " " + l.limit);
        System.out.println(l.describe() + " / " + l.describe("a") + " / " + l.describe("a", 2, null, 'c', 1.5));
        Object[] parts = {"x", 1};
        System.out.println(l.describe(parts));
        System.out.println(l.sub(10, 3));
        System.out.println(l.sub(next(), next() * 10));
        String s = l.convert("text", String.class);
        Integer n = l.convert(42, Integer.class);
        System.out.println(s.length() + " " + (n + 1));
        String picked = Ledger.pick("first", "second", false);
        int pickedInt = Ledger.pick(1, 2, true);
        System.out.println(picked + " " + pickedInt);
        Row row = l.query("alpha", (key, len) -> new Row(key, len));
        Integer len = l.query("be", (key, k) -> k * 10);
        String viaRef = l.query("gamma", Main::render);
        System.out.println(row + " " + len + " " + viaRef);
        RowFn<String> fn = (key, k) -> key + k;
        System.out.println(l.query("d", fn) + " " + fn.map("direct", 6));
        List<Row> rows = l.queryAll(Row::new, "a", "bb", "ccc");
        System.out.println(rows + " " + rows.get(2).n());
        Template up = new Upper(">", 1);
        Template loud = new Loud();
        System.out.println(up.run("abc") + " " + loud.run("hi") + " " + loud.prefix());
        System.out.println(loud instanceof Upper);
        try {
            l.check(true);
            l.check(false);
        } catch (LedgerException e) {
            System.out.println(e.getMessage() + " " + e.getCode() + " " + (e instanceof RuntimeException));
        }
        try {
            throw new AppFailure("boom");
        } catch (LedgerException e) {
            System.out.println(e.getMessage() + " " + e.getCode() + " " + (e instanceof AppFailure) + " " + ((AppFailure) e).detail);
        }
        try {
            Ledger none = null;
            none.name();
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
    }

    static String render(String key, int n) {
        return key.substring(0, 1) + n;
    }
}
