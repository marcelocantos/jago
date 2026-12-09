package stress;

public class Deep {
    // Innermost type argument sits past ExportPlugin.encode's depth cap of 12.
    static java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<String>>>>>>>>>>>>>>>>>>>> tooDeep() { return null; }

    // Twelve type-argument steps: the cap is depth > 12, so this one should survive.
    static java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<java.util.List<String>>>>>>>>>>>> atCap() { return null; }

    static Object useTooDeep() { return tooDeep(); }

    static Object useAtCap() { return atCap(); }
}
