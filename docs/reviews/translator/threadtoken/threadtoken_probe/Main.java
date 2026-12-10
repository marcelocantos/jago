package cases.threadtoken_probe;

public class Main {
    interface Worker {
        int work(int x);
    }

    static class PureWorker implements Worker {
        @Override public int work(int x) { return x * 2; }
    }

    static class SyncWorker implements Worker {
        private final Object lock = new Object();
        @Override public int work(int x) {
            synchronized (lock) { return x + 1; }
        }
    }

    interface PureIface {
        int calc(int x);
    }

    static class PureImpl implements PureIface {
        @Override public int calc(int x) { return x - 1; }
    }

    static int pureLeaf(int a, int b) { return a + b; }
    static int pureCaller(int a) { return pureLeaf(a, 10); }
    static String threadLeaf() { return Thread.currentThread().getName(); }
    static String threadIndirect() { return threadLeaf(); }
    static int callsPureIface(PureIface p) { return p.calc(5); }
    static int callsWorkerIface(Worker w) { return w.work(5); }
    static Runnable returnsLambdaUsingThread() {
        return () -> { Thread.currentThread().getName(); };
    }
    static Runnable returnsPureLambda() {
        return () -> { int x = pureLeaf(1, 2); };
    }

    public static void main(String[] args) {
        System.out.println(pureCaller(1) + callsPureIface(new PureImpl()) + callsWorkerIface(new PureWorker()));
    }
}
