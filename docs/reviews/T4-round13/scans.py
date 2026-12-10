"""Each scan sees an isolated archive. Only the tested annotation can name the remote package."""
import io
import json
from pathlib import Path
import subprocess
import sys
import zipfile

root, original, binary = map(Path, sys.argv[1:])
j = Path(subprocess.check_output(["/usr/libexec/java_home", "-v","21"],text=True).strip())/"bin"
libs=root/"seed-libs"
libs.mkdir(exist_ok=True)
loader={}
with zipfile.ZipFile(original) as jar:
    for n in jar.namelist():
        if n.startswith("org/springframework/boot/loader/") or n in ("BOOT-INF/","BOOT-INF/lib/","BOOT-INF/classes/"):
            loader[n]=jar.read(n)
        elif n.startswith("BOOT-INF/lib/") and Path(n).name.startswith(("spring-context-","spring-beans-","spring-aop-","spring-core-","spring-expression-","commons-logging-","micrometer-observation-","micrometer-commons-")):
            (libs/Path(n).name).write_bytes(jar.read(n))

cases=[
    ("marker","@ComponentScan(basePackageClasses=pantry.Tag.class)","pantry",True),
    ("placeholder",'@ComponentScan(basePackages="${review.scan}")',"pantry",False),
    ("empty",'@ComponentScan("")',"entry",False),
    ("subonly",'@ComponentScan("pantry")',"pantry.deep",False),
    ("split",'@ComponentScan("pantry")',"pantry",False),
]
for case, scan, pkg, marker in cases:
    work=root/("scan-"+case)
    work.mkdir(exist_ok=True)
    classes=work/"classes"
    app="""package entry;
import org.springframework.context.annotation.*;
@Configuration(proxyBeanMethods=false)
SCAN
public class Start {
    public static void main(String[] args) {
        try (var c=new AnnotationConfigApplicationContext(Start.class)) {
            System.out.println("RESULT "+c.getBean("dish"));
        }
    }
}
""".replace("SCAN",scan)
    sources={"entry/Start":app,pkg.replace(".","/")+"/Pan":"""package PKG;
import org.springframework.context.annotation.*;
@Configuration(proxyBeanMethods=false)
public class Pan {
    @Bean public String dish() {
        return org.springframework.util.StringUtils.trimAllWhitespace("Pine Apple");
    }
}
""".replace("PKG",pkg)}
    if marker or case=="split": sources["pantry/Tag"]="package pantry; public interface Tag {}"
    paths=[]
    for name,code in sources.items():
        p=work/(name+".java"); p.parent.mkdir(parents=True,exist_ok=True);p.write_text(code); paths.append(p)
    subprocess.run([j/"javac","-proc:none","-g","-d",classes,"-cp",str(libs/"*"),*paths],check=True)
    dep=io.BytesIO()
    with zipfile.ZipFile(dep,"w") as jar:
        dirs=set()
        for n in sources:
            if n=="entry/Start" or (case=="split" and n=="pantry/Tag"): continue
            for parent in Path(n).parents:
                if str(parent)!="." and parent not in dirs:
                    jar.writestr(str(parent)+"/",b""); dirs.add(parent)
            jar.write(classes/(n+".class"),n+".class")
    target=work/"app.jar"
    with zipfile.ZipFile(target,"w") as jar:
        jar.writestr("META-INF/MANIFEST.MF","Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\nStart-Class: entry.Start\r\n\r\n")
        for n,data in loader.items(): jar.writestr(n,data)
        for path in libs.glob("*.jar"): jar.write(path,"BOOT-INF/lib/"+path.name)
        jar.writestr("BOOT-INF/lib/kitchen.jar",dep.getvalue())
        for n in ["entry/Start"]+(["pantry/Tag"] if case=="split" else []):
            jar.writestr("BOOT-INF/classes/"+str(Path(n).parent)+"/",b"")
            jar.write(classes/(n+".class"),"BOOT-INF/classes/"+n+".class")
    proc=subprocess.run([j/"java","-Xmx256m","-Dreview.scan=pantry","-jar",target],text=True,capture_output=True,check=True)
    assert "RESULT PineApple" in proc.stdout.splitlines()
    subprocess.run([binary,"sweep","-o",work/"report.json",target],check=True,capture_output=True)
    report=json.loads((work/"report.json").read_text())
    n=pkg.replace(".","/")+"/Pan"
    print(case,n,"RESULT PineApple","kept",n in report["kept_library_classes"],"participant",
          [p["kind"] for p in report["participants"] or [] if p["class"]==n],"open trim site",
          any(m["status"]=="open" and ".trimAllWhitespace(" in m["member"] and any(s["class"]==n for s in m["sites"]) for m in report["seam_members"] or []),flush=True)
