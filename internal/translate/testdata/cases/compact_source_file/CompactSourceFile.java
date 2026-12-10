import module java.base;

/// A compact source file (JEP 512, Java 25): no class declaration, a
/// module import in place of the usual imports, an instance `main`, and
/// Markdown documentation comments (JEP 467).
///
/// ```java
/// int example = 1;
/// ```
int counter = 3;

static final String GREETING = "hello";

record Item(String name, int qty) {}

enum Mode { FAST, SLOW }

/// Doubles a value. Returns `x * 2`.
///
/// - [#counter] is read by [#next()]
/// @param x the value to double
int twice(int x) {
    return x * 2;
}

int next() {
    return ++counter;
}

static String shout(String s) {
    return s.toUpperCase() + "!";
}

String describe(Mode m) {
    return switch (m) {
        case FAST -> "fast " + twice(next());
        case SLOW -> "slow " + counter;
    };
}

void main() {
    List<String> names = new ArrayList<>();
    names.add(GREETING);
    names.add(shout("world"));
    Map<String, Integer> sizes = new TreeMap<>();
    for (String n : names) {
        sizes.put(n, n.length());
    }
    System.out.println(names + " " + sizes);
    System.out.println(describe(Mode.FAST) + " " + describe(Mode.SLOW));
    var items = Stream.of(new Item("a", 2), new Item("b", 5), new Item("c", 1))
        .sorted(Comparator.comparingInt(Item::qty).reversed())
        .map(Item::name)
        .collect(Collectors.joining(","));
    System.out.println(items + " " + Math.max(counter, 2) + " " + Optional.of(counter).map(c -> c * 10).orElse(0));
}
