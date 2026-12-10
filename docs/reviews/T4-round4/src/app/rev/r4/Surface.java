package rev.r4;

import java.lang.foreign.Arena;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.SymbolLookup;
import java.lang.management.ManagementFactory;
import java.lang.management.MemoryMXBean;
import javax.management.MBeanServer;
import javax.management.MBeanServerFactory;
import javax.management.ObjectName;

/**
 * Members of the packages denied whole, and the platform MXBean reads
 * that are not in those packages.
 */
public class Surface {
    public void segment() {
        MemorySegment.ofArray(new byte[] {1});
    }

    public void arena() {
        Arena.ofConfined().close();
    }

    public SymbolLookup library() {
        return SymbolLookup.libraryLookup("c", Arena.global());
    }

    public void mxBean() {
        MemoryMXBean bean = ManagementFactory.getMemoryMXBean();
        bean.getHeapMemoryUsage();
    }

    public int mbeanCount() {
        MBeanServer server = ManagementFactory.getPlatformMBeanServer();
        return server.getMBeanCount();
    }

    public void query(MBeanServer server) throws Exception {
        server.queryNames(new ObjectName("java.lang:type=Memory"), null);
    }

    public void newServer() {
        MBeanServerFactory.createMBeanServer();
    }
}
