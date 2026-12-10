"""Extend the frozen listener and method-entry tracer for the two new services."""
from pathlib import Path
import sys

w, dest = map(Path, sys.argv[1:])
r = w / "docs/reviews/T4-round13"
listener = (r / "BootWitness.java").read_text()
listener = listener.replace('name.startsWith("org.linlinjava.")', 'name.startsWith("org.apache.shenyu.")')
(dest / "BootWitness.java").write_text(listener)
trace = (w / "docs/reviews/T4-round14/LibraryTrace.java").read_text()
start = trace.index("                String jar = null;")
end = trace.index("                String prefix", start)
trace = trace[:start] + '''                if (!jars.contains(name)) return null;
                String jar = "application";
''' + trace[end:]
trace = '\n'.join(line for line in trace.splitlines() if "if ((setters" not in line)
(dest / "LibraryTrace.java").write_text(trace + '\n')
