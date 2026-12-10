package cases.r2_cc_timer_phaser;

import java.util.concurrent.Executors;
import java.util.concurrent.Phaser;

/** Phaser and a scheduled executor are unmodelled. They must be diagnosed. */
public class Main {
    public static void main(String[] args) {
        Phaser p = new Phaser(1);
        System.out.println(p.getPhase());
        var ex = Executors.newSingleThreadScheduledExecutor();
        ex.shutdown();
    }
}
