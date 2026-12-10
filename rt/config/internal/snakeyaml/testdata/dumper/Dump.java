// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.PrintStream;
import java.io.Reader;
import java.nio.charset.StandardCharsets;
import java.nio.file.DirectoryStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.Collections;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;
import org.yaml.snakeyaml.DumperOptions;
import org.yaml.snakeyaml.LoaderOptions;
import org.yaml.snakeyaml.Yaml;
import org.yaml.snakeyaml.constructor.SafeConstructor;
import org.yaml.snakeyaml.error.Mark;
import org.yaml.snakeyaml.error.MarkedYAMLException;
import org.yaml.snakeyaml.nodes.CollectionNode;
import org.yaml.snakeyaml.nodes.MappingNode;
import org.yaml.snakeyaml.nodes.Node;
import org.yaml.snakeyaml.nodes.NodeTuple;
import org.yaml.snakeyaml.nodes.ScalarNode;
import org.yaml.snakeyaml.nodes.SequenceNode;
import org.yaml.snakeyaml.nodes.Tag;
import org.yaml.snakeyaml.reader.ReaderException;
import org.yaml.snakeyaml.reader.UnicodeReader;
import org.yaml.snakeyaml.resolver.Resolver;

/**
 * The differential oracle for the Go port of SnakeYAML's composer: runs the real SnakeYAML's
 * composeAll over input files and prints the canonical dump that snakeyaml.Dump prints in Go.
 *
 * <pre>
 * java -cp snakeyaml-2.7.jar Dump.java [--profile boot|strict|defaults] FILE.yaml   (dump to stdout)
 * java -cp snakeyaml-2.7.jar Dump.java [--profile boot|strict|defaults] DIR         (write DIR/NAME.expected
 *                                                                           for every DIR/NAME.yaml)
 * </pre>
 *
 * Profile "boot" is what Spring Boot's OriginTrackedYamlLoader configures: no timestamp resolver,
 * unlimited collection aliases, recursive keys allowed, unlimited code points, default nesting
 * depth. Profile "strict" is LoaderOptions' defaults with small limits (code points 200,
 * collection aliases 2) and the standard Resolver, to exercise the limits and the timestamp
 * resolver. Profile "defaults" keeps LoaderOptions' defaults (so Options' zero values) except a
 * nesting depth limit of 5.
 */
public class Dump {

  /** Spring Boot's OriginTrackedYamlLoader.NoTimestampResolver. */
  static class NoTimestampResolver extends Resolver {
    @Override
    public void addImplicitResolver(Tag tag, Pattern regexp, String first, int limit) {
      if (tag == Tag.TIMESTAMP) {
        return;
      }
      super.addImplicitResolver(tag, regexp, first, limit);
    }
  }

  static Yaml newYaml(String profile) {
    LoaderOptions options = new LoaderOptions();
    Resolver resolver;
    if (profile.equals("boot")) {
      options.setAllowDuplicateKeys(false);
      options.setMaxAliasesForCollections(Integer.MAX_VALUE);
      options.setAllowRecursiveKeys(true);
      options.setCodePointLimit(Integer.MAX_VALUE);
      resolver = new NoTimestampResolver();
    } else if (profile.equals("strict")) {
      options.setCodePointLimit(200);
      options.setMaxAliasesForCollections(2);
      resolver = new Resolver();
    } else if (profile.equals("defaults")) {
      // LoaderOptions' own defaults (50 collection aliases, 3 MB, depth 50) except a depth
      // limit of 5, with the standard resolver.
      options.setNestingDepthLimit(5);
      resolver = new Resolver();
    } else {
      throw new IllegalArgumentException("unknown profile " + profile);
    }
    DumperOptions dumper = new DumperOptions();
    return new Yaml(new SafeConstructor(options), new org.yaml.snakeyaml.representer.Representer(dumper),
        dumper, options, resolver);
  }

  static String quote(String s) {
    StringBuilder sb = new StringBuilder("\"");
    s.codePoints().forEach(r -> {
      if (r >= 0xD800 && r <= 0xDFFF) {
        r = 0xFFFD; // a lone surrogate; Go has U+FFFD there
      }
      if (r == '"') {
        sb.append("\\\"");
      } else if (r == '\\') {
        sb.append("\\\\");
      } else if (r == '\n') {
        sb.append("\\n");
      } else if (r == '\r') {
        sb.append("\\r");
      } else if (r == '\t') {
        sb.append("\\t");
      } else if (r < 0x20 || (r >= 0x7F && r <= 0x9F) || r == 0x2028 || r == 0x2029 || r == 0xFEFF
          || r == 0xFFFD) {
        sb.append("\\u{").append(Integer.toHexString(r).toUpperCase()).append("}");
      } else {
        sb.appendCodePoint(r);
      }
    });
    return sb.append('"').toString();
  }

  static String optQuote(String s) {
    return s == null || s.isEmpty() ? "-" : quote(s);
  }

  static String optMark(Mark m) {
    return m == null ? "-" : m.getLine() + ":" + m.getColumn();
  }

  static void dumpNode(StringBuilder sb, Node n, int depth, Map<Node, Integer> ids) {
    String pad = "  ".repeat(depth);
    Integer seen = ids.get(n);
    if (seen != null) {
      sb.append(pad).append("ref #").append(seen).append('\n');
      return;
    }
    int id = ids.size();
    ids.put(n, id);
    String anchor = n.getAnchor() == null ? "-" : quote(n.getAnchor());
    Mark m = n.getStartMark();
    if (n instanceof ScalarNode) {
      ScalarNode s = (ScalarNode) n;
      String style;
      switch (s.getScalarStyle()) {
        case SINGLE_QUOTED:
          style = "single";
          break;
        case DOUBLE_QUOTED:
          style = "double";
          break;
        case LITERAL:
          style = "literal";
          break;
        case FOLDED:
          style = "folded";
          break;
        default:
          style = "plain";
      }
      sb.append(pad).append('#').append(id).append(" scalar tag=").append(quote(n.getTag().getValue()))
          .append(" style=").append(style).append(" twoSteps=").append(n.isTwoStepsConstruction())
          .append(" at=").append(m.getLine()).append(':').append(m.getColumn()).append(" anchor=")
          .append(anchor).append(" value=").append(quote(s.getValue())).append('\n');
    } else if (n instanceof SequenceNode) {
      SequenceNode q = (SequenceNode) n;
      sb.append(pad).append('#').append(id).append(" sequence tag=").append(quote(n.getTag().getValue()))
          .append(" flow=").append(q.getFlowStyle() == DumperOptions.FlowStyle.FLOW)
          .append(" twoSteps=").append(n.isTwoStepsConstruction()).append(" at=").append(m.getLine())
          .append(':').append(m.getColumn()).append(" anchor=").append(anchor).append(" items=")
          .append(q.getValue().size()).append('\n');
      for (Node it : q.getValue()) {
        dumpNode(sb, it, depth + 1, ids);
      }
    } else {
      MappingNode mp = (MappingNode) n;
      sb.append(pad).append('#').append(id).append(" mapping tag=").append(quote(n.getTag().getValue()))
          .append(" flow=").append(mp.getFlowStyle() == DumperOptions.FlowStyle.FLOW)
          .append(" merged=").append(mp.isMerged()).append(" twoSteps=")
          .append(n.isTwoStepsConstruction()).append(" at=").append(m.getLine()).append(':')
          .append(m.getColumn()).append(" anchor=").append(anchor).append(" pairs=")
          .append(mp.getValue().size()).append('\n');
      for (NodeTuple t : mp.getValue()) {
        sb.append(pad).append("  key:\n");
        dumpNode(sb, t.getKeyNode(), depth + 2, ids);
        sb.append(pad).append("  value:\n");
        dumpNode(sb, t.getValueNode(), depth + 2, ids);
      }
    }
  }

  static String dump(String profile, byte[] data) {
    StringBuilder sb = new StringBuilder();
    Yaml yaml = newYaml(profile);
    try {
      Reader reader = new UnicodeReader(new ByteArrayInputStream(data));
      int i = 0;
      for (Node doc : yaml.composeAll(reader)) {
        sb.append("document ").append(i++).append('\n');
        dumpNode(sb, doc, 1, new IdentityHashMap<>());
      }
    } catch (Throwable e) {
      String context = null;
      String problem;
      Mark contextMark = null;
      Mark problemMark = null;
      if (e instanceof MarkedYAMLException) {
        MarkedYAMLException me = (MarkedYAMLException) e;
        context = me.getContext();
        contextMark = me.getContextMark();
        problem = me.getProblem();
        problemMark = me.getProblemMark();
      } else {
        problem = e.getMessage();
      }
      sb.append("error: ").append(e.getClass().getSimpleName());
      sb.append(" | context=").append(optQuote(context));
      sb.append(" | problem=").append(quote(problem == null ? "" : problem));
      sb.append(" | contextMark=").append(optMark(contextMark));
      sb.append(" | problemMark=").append(optMark(problemMark));
      if (e instanceof ReaderException) {
        ReaderException re = (ReaderException) e;
        sb.append(" | codePoint=0x").append(Integer.toHexString(re.getCodePoint()).toUpperCase())
            .append(" position=").append(re.getPosition());
      }
      sb.append('\n');
    }
    sb.append("end\n");
    return sb.toString();
  }

  public static void main(String[] args) throws IOException {
    String profile = "boot";
    List<String> paths = new ArrayList<>();
    for (int i = 0; i < args.length; i++) {
      if (args[i].equals("--profile")) {
        profile = args[++i];
      } else {
        paths.add(args[i]);
      }
    }
    PrintStream out = new PrintStream(System.out, false, "UTF-8");
    for (String p : paths) {
      Path path = Paths.get(p);
      if (Files.isDirectory(path)) {
        List<Path> files = new ArrayList<>();
        try (DirectoryStream<Path> ds = Files.newDirectoryStream(path, "*.yaml")) {
          for (Path f : ds) {
            files.add(f);
          }
        }
        Collections.sort(files);
        for (Path f : files) {
          String name = f.getFileName().toString();
          Path expected = f.resolveSibling(name.substring(0, name.length() - ".yaml".length()) + ".expected");
          Files.write(expected, dump(profile, Files.readAllBytes(f)).getBytes(StandardCharsets.UTF_8));
        }
      } else {
        out.print(dump(profile, Files.readAllBytes(path)));
      }
    }
    out.flush();
  }
}
