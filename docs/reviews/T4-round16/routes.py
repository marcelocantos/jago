"""Build a plain Boot launcher archive, with all computed targets in a separate library."""
from pathlib import Path
import subprocess,sys,zipfile
w,s,ref,d = map(Path,sys.argv[1:])
p=s/"routes"
p.mkdir(exist_ok=True)
j=Path(subprocess.check_output(["/usr/libexec/java_home","-v","21"],text=True).strip())/"bin"
libs=s/"rest-w/exploded/BOOT-INF/lib"
paths=[d/"Routes.java"]
for name in ["hidden.Registered","hidden.Selected","hidden.Posted","hidden.Product","hidden.Maker","hidden.Made","remote.ScanHit","remote.Guarded"]:
    pkg,cls=name.split(".")
    directory=p/"src"/pkg
    directory.mkdir(parents=True,exist_ok=True)
    code=f"""package {pkg};
public class {cls} {{
    public {cls}() {{
        System.out.println(org.springframework.util.StringUtils.trimAllWhitespace("CONSTRUCT {cls}"));
    }}
}}
"""
    if cls in ("ScanHit","Guarded"):
        annotations="@org.springframework.stereotype.Component\n"
        if cls=="Guarded": annotations+='@org.springframework.context.annotation.Profile("sleeping")\n'
        code=code.replace("public class",annotations+"public class")
    if cls=="Maker":
        code=code.replace("class Maker {","class Maker implements org.springframework.beans.factory.FactoryBean<Product> {\n    public Class<?> getObjectType(){return Product.class;}\n    public Product getObject(){return new Product();}")
    path=directory/(cls+".java")
    path.write_text(code)
    paths.append(path)
subprocess.run([j/"javac","-proc:none","-g","-cp",str(libs/"*"),"-d",p/"classes",*paths],check=True)
subprocess.run([j/"jar","cf",p/"targets.jar","-C",p/"classes","hidden","-C",p/"classes","remote"],check=True)
with zipfile.ZipFile(ref) as base, zipfile.ZipFile(p/"app.jar","w") as out:
    out.writestr("META-INF/MANIFEST.MF","Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\nStart-Class: entry.Routes\r\n\r\n")
    for n in base.namelist():
        if n.startswith("org/springframework/boot/loader/") or n in ("BOOT-INF/","BOOT-INF/lib/","BOOT-INF/classes/") or (n.startswith("BOOT-INF/lib/") and n.endswith(".jar")): out.writestr(n,base.read(n))
    for path in sorted((p/"classes/entry").rglob("*.class")): out.write(path,"BOOT-INF/classes/entry/"+path.name)
    out.write(p/"targets.jar","BOOT-INF/lib/targets.jar")
b=w/"bin/jago"
for config,extra in [("awake",[]),("second",["--spring.profiles.active=sleeping"])]:
    subprocess.run([b,"witness","-work",p/config,"-config",config,"-o",p/(config+".json"),p/"app.jar","--outside.scan=remote",*extra],check=True)
for name,flags in [("static",[]),("one",["-facts",p/"awake.json"]),("two",["-facts",p/"awake.json","-facts",p/"second.json"])]:
    subprocess.run([b,"sweep",*flags,"-o",p/(name+".json"),p/"app.jar"],check=True)
