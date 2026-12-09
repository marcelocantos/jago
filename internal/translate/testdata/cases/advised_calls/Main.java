package cases.advised_calls;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static List<String> log = new ArrayList<>();

    interface Accounts {
        int deposit(String who, int amount);

        int balance(String who);
    }

    static class Bank implements Accounts {
        private int total;

        public int deposit(String who, int amount) {
            log.add("deposit " + who + " " + amount);
            total += amount;
            return audit(who);
        }

        public int balance(String who) {
            return total;
        }

        int audit(String who) {
            log.add("audit " + who);
            return balance(who);
        }
    }

    static class Teller {
        private final Accounts accounts;
        private final Bank bank;

        Teller(Bank bank) {
            this.accounts = bank;
            this.bank = bank;
        }

        int serve(String who) {
            int a = accounts.deposit(who, 10);
            int b = bank.deposit(who, 5);
            return a + b + bank.audit(who) + accounts.balance(who);
        }
    }

    public static void main(String[] args) {
        Bank bank = new Bank();
        Teller t = new Teller(bank);
        System.out.println(t.serve("ann"));
        System.out.println(log);
    }
}
