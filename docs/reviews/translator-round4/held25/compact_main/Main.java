import module java.base;

/// Include an instance main and an unnamed lambda operand in the same compact file.
void main() {
    var sum = Stream.of(2, 3, 4).reduce(1, (a, b) -> a * b);
    System.out.println(sum);
}
