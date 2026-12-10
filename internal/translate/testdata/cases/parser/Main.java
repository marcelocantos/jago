package cases.parser;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** A recursive-descent parser and evaluator for arithmetic with variables. */
public class Main {
    enum Kind {
        NUMBER, IDENT, OP, LPAREN, RPAREN, COMMA, END
    }

    record Token(Kind kind, String text, int pos) {
        @Override
        public String toString() {
            return kind + (text.isEmpty() ? "" : "(" + text + ")");
        }
    }

    static class SyntaxError extends RuntimeException {
        final int pos;

        SyntaxError(String message, int pos) {
            super(message + " at " + pos);
            this.pos = pos;
        }
    }

    static List<Token> tokenize(String src) {
        List<Token> out = new ArrayList<>();
        int i = 0;
        while (i < src.length()) {
            char c = src.charAt(i);
            if (Character.isWhitespace(c)) {
                i++;
            } else if (Character.isDigit(c) || c == '.') {
                int start = i;
                while (i < src.length() && (Character.isDigit(src.charAt(i)) || src.charAt(i) == '.')) {
                    i++;
                }
                out.add(new Token(Kind.NUMBER, src.substring(start, i), start));
            } else if (Character.isLetter(c) || c == '_') {
                int start = i;
                while (i < src.length() && (Character.isLetterOrDigit(src.charAt(i)) || src.charAt(i) == '_')) {
                    i++;
                }
                out.add(new Token(Kind.IDENT, src.substring(start, i), start));
            } else if ("+-*/^%".indexOf(c) >= 0) {
                out.add(new Token(Kind.OP, String.valueOf(c), i++));
            } else if (c == '(') {
                out.add(new Token(Kind.LPAREN, "", i++));
            } else if (c == ')') {
                out.add(new Token(Kind.RPAREN, "", i++));
            } else if (c == ',') {
                out.add(new Token(Kind.COMMA, "", i++));
            } else {
                throw new SyntaxError("unexpected '" + c + "'", i);
            }
        }
        out.add(new Token(Kind.END, "", src.length()));
        return out;
    }

    sealed interface Expr permits Num, Var, Bin, Neg, Call {
    }

    record Num(double value) implements Expr {
    }

    record Var(String name) implements Expr {
    }

    record Bin(char op, Expr left, Expr right) implements Expr {
    }

    record Neg(Expr operand) implements Expr {
    }

    record Call(String fn, List<Expr> args) implements Expr {
    }

    static class Parser {
        private final List<Token> tokens;
        private int pos;

        Parser(List<Token> tokens) {
            this.tokens = tokens;
        }

        private Token peek() {
            return tokens.get(pos);
        }

        private Token next() {
            return tokens.get(pos++);
        }

        private boolean op(String s) {
            Token t = peek();
            if (t.kind() == Kind.OP && t.text().equals(s)) {
                pos++;
                return true;
            }
            return false;
        }

        Expr parse() {
            Expr e = sum();
            if (peek().kind() != Kind.END) {
                throw new SyntaxError("unexpected " + peek(), peek().pos());
            }
            return e;
        }

        private Expr sum() {
            Expr left = product();
            while (true) {
                if (op("+")) {
                    left = new Bin('+', left, product());
                } else if (op("-")) {
                    left = new Bin('-', left, product());
                } else {
                    return left;
                }
            }
        }

        private Expr product() {
            Expr left = unary();
            while (true) {
                if (op("*")) {
                    left = new Bin('*', left, unary());
                } else if (op("/")) {
                    left = new Bin('/', left, unary());
                } else if (op("%")) {
                    left = new Bin('%', left, unary());
                } else {
                    return left;
                }
            }
        }

        private Expr unary() {
            if (op("-")) {
                return new Neg(unary());
            }
            return power();
        }

        private Expr power() {
            Expr base = atom();
            if (op("^")) {
                return new Bin('^', base, unary());
            }
            return base;
        }

        private Expr atom() {
            Token t = next();
            switch (t.kind()) {
                case NUMBER:
                    try {
                        return new Num(Double.parseDouble(t.text()));
                    } catch (NumberFormatException e) {
                        throw new SyntaxError("bad number " + t.text(), t.pos());
                    }
                case IDENT:
                    if (peek().kind() == Kind.LPAREN) {
                        next();
                        List<Expr> args = new ArrayList<>();
                        if (peek().kind() != Kind.RPAREN) {
                            do {
                                args.add(sum());
                            } while (peek().kind() == Kind.COMMA && next() != null);
                        }
                        expect(Kind.RPAREN);
                        return new Call(t.text(), args);
                    }
                    return new Var(t.text());
                case LPAREN:
                    Expr inner = sum();
                    expect(Kind.RPAREN);
                    return inner;
                default:
                    throw new SyntaxError("unexpected " + t, t.pos());
            }
        }

        private void expect(Kind kind) {
            Token t = next();
            if (t.kind() != kind) {
                throw new SyntaxError("expected " + kind + " but found " + t, t.pos());
            }
        }
    }

    static double eval(Expr e, Map<String, Double> env) {
        return switch (e) {
            case Num n -> n.value();
            case Var v -> {
                Double value = env.get(v.name());
                if (value == null) {
                    throw new IllegalStateException("undefined variable " + v.name());
                }
                yield value;
            }
            case Neg n -> -eval(n.operand(), env);
            case Bin b -> {
                double l = eval(b.left(), env), r = eval(b.right(), env);
                yield switch (b.op()) {
                    case '+' -> l + r;
                    case '-' -> l - r;
                    case '*' -> l * r;
                    case '/' -> l / r;
                    case '%' -> l % r;
                    case '^' -> Math.pow(l, r);
                    default -> throw new IllegalStateException("operator " + b.op());
                };
            }
            case Call c -> {
                List<Double> args = new ArrayList<>();
                for (Expr a : c.args()) {
                    args.add(eval(a, env));
                }
                yield switch (c.fn()) {
                    case "max" -> args.stream().mapToDouble(Double::doubleValue).max().orElse(Double.NaN);
                    case "min" -> args.stream().mapToDouble(Double::doubleValue).min().orElse(Double.NaN);
                    case "abs" -> Math.abs(args.get(0));
                    case "sqrt" -> Math.sqrt(args.get(0));
                    case "sum" -> args.stream().mapToDouble(Double::doubleValue).sum();
                    default -> throw new IllegalStateException("unknown function " + c.fn() + "/" + args.size());
                };
            }
        };
    }

    static String show(Expr e) {
        if (e instanceof Num n) {
            return n.value() == Math.rint(n.value()) ? String.valueOf((long) n.value()) : String.valueOf(n.value());
        } else if (e instanceof Var v) {
            return v.name();
        } else if (e instanceof Neg n) {
            return "(-" + show(n.operand()) + ")";
        } else if (e instanceof Bin b) {
            return "(" + show(b.left()) + " " + b.op() + " " + show(b.right()) + ")";
        } else if (e instanceof Call c) {
            StringBuilder sb = new StringBuilder(c.fn()).append('(');
            for (int i = 0; i < c.args().size(); i++) {
                sb.append(i > 0 ? ", " : "").append(show(c.args().get(i)));
            }
            return sb.append(')').toString();
        }
        throw new AssertionError(e);
    }

    public static void main(String[] args) {
        Map<String, Double> env = new LinkedHashMap<>();
        env.put("x", 3.0);
        env.put("y", -2.5);
        env.put("rate", 0.07);
        System.out.println(tokenize("max(x, 2) * -y^2"));
        for (String src : new String[] {"1 + 2 * 3", "(1 + 2) * 3", "2 ^ 3 ^ 2", "-x ^ 2", "10 / 4 - 1", "7 % 4 * 2", "x * y + rate", "max(x, y, 10 / 3) - min(1, 2)", "sqrt(abs(y) * 10)", "sum()", "sum(1, 2, 3, 4) / 4", "1 / 0", "0 / 0 + 1", "2 * (3 + (4 - (5 * 6)))", "1.5e3", "a + 1", "nosuch(1)", "1 +", "(1 + 2", "1 2", "3 $ 4", ")", "", "1..2 + 1", "max(1,)"}) {
            try {
                Expr e = new Parser(tokenize(src)).parse();
                System.out.println(src + " => " + show(e) + " = " + eval(e, env));
            } catch (SyntaxError e) {
                System.out.println(src + " => syntax: " + e.getMessage() + " [" + e.pos + "]");
            } catch (IllegalStateException e) {
                System.out.println(src + " => runtime: " + e.getMessage());
            }
        }
        Expr shared = new Parser(tokenize("x + 1")).parse();
        Expr same = new Parser(tokenize("x+1")).parse();
        System.out.println(shared.equals(same) + " " + (shared.hashCode() == same.hashCode()) + " " + shared + " " + new Token(Kind.OP, "+", 2).equals(new Token(Kind.OP, "+", 2)) + " " + new Num(0.0).equals(new Num(-0.0)) + " " + new Num(Double.NaN).equals(new Num(Double.NaN)));
    }
}
