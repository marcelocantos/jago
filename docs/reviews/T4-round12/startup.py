"""Boot the untouched REST service with a separate listener jar on Boot's classpath."""
from pathlib import Path
import subprocess
import sys

work, service = map(Path, sys.argv[1:])
java = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()) / "bin"
source = Path(__file__).with_name("StartupWitness.java").resolve()
destination = work / "witness"
destination.mkdir(exist_ok=True)
subprocess.run([java / "javac", "-d", destination, "-cp", str(work / "BOOT-INF/lib/*"), source], check=True)
metadata = destination / "META-INF"
metadata.mkdir(exist_ok=True)
(metadata / "spring.factories").write_text("org.springframework.context.ApplicationListener=review.StartupWitness\n")
jar = work / "listener.jar"
subprocess.run([java / "jar", "cf", jar, "-C", destination, "."], check=True)
for profile in ("false", "true"):
    with (work / f"startup-{profile}.log").open("w") as out:
        subprocess.run([java / "java", "-Ddebug", "-verbose:class", f"-Dloader.path={jar}",
                        "-cp", service, "org.springframework.boot.loader.launch.PropertiesLauncher",
                        "--server.address=127.0.0.1", "--server.port=0", "--spring.jmx.enabled=false",
                        f"--petclinic.security.enable={profile}"], cwd=work, stdout=out,
                       stderr=subprocess.STDOUT, check=True, timeout=120)
