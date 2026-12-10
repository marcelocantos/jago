package cases.text_blocks;

public class Main {
    public static void main(String[] args) {
        String json = """
            {
              "name": "jago",
              "tags": ["a", "b"]
            }
            """;
        System.out.print(json);
        System.out.println(json.length() + " " + json.lines().count() + " " + json.endsWith("\n"));
        String oneLine = """
            first \
            second \
            third""";
        System.out.println(oneLine + "|" + oneLine.length());
        String spaced = """
            keep\s\s
            trailing\ttab
            quote: \""" and "plain" and \\ backslash
            """;
        System.out.println(spaced.replace(' ', '.').replace('\t', '>'));
        String indented = """
              deeper
            base
                deepest
            """;
        System.out.print(indented);
        String sql = """
            SELECT id, name
              FROM owners
             WHERE last_name LIKE '%s'
            """.formatted("Fr%");
        System.out.print(sql);
        System.out.println("  x\n   y\n z".stripIndent() + "|" + " a\\tb\\n".translateEscapes() + "|" + "".isEmpty() + " " + """
            """.isEmpty());
        String unicode = "tab\there é 中 😀 \0 \7 \123 \b\f\r".replace("\r", "<CR>").replace("\b", "<BS>").replace("\f", "<FF>").replace("\0", "<NUL>").replace("\7", "<BEL>");
        System.out.println(unicode + " " + unicode.length());
    }
}
