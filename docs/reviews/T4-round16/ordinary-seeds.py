from pathlib import Path
from zipfile import ZipFile
import subprocess,sys
from archives import JARS

w,s,c,d=map(Path,sys.argv[1:5])
j=Path(subprocess.check_output(["/usr/libexec/java_home","-v","21"],text=True).strip())/"bin"
for n,svc,main in [("OrdinaryBoot","portal","audit.ordinary.OrdinaryBoot"),("LifeBoot","portal","audit.life.LifeBoot"),("RepoBoot","rest","audit.jpa.RepoBoot"),("MapperBoot","shenyu","audit.mybatis.MapperBoot")]:
    if sys.argv[5:] and n not in sys.argv[5:]:continue
    p=s/n
    p.mkdir(exist_ok=True)
    libs=(s/"rest-w/exploded" if svc=="rest" else s/svc)/"BOOT-INF/lib"
    subprocess.run([j/"javac","-proc:none","-g","-d",p/"classes","-cp",str(libs/"*"),d/(n+".java")],check=True)
    with ZipFile(c/JARS[svc]) as ref, ZipFile(p/"app.jar","w") as jar:
        jar.writestr("META-INF/MANIFEST.MF","Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\nStart-Class: "+main+"\r\n\r\n")
        for name in ref.namelist():
            if name.startswith("org/springframework/boot/loader/") or name in ("BOOT-INF/","BOOT-INF/lib/","BOOT-INF/classes/") or name.startswith("BOOT-INF/lib/") and name.endswith(".jar") and not Path(name).name.startswith(("mall-","shenyu-")):jar.writestr(name,ref.read(name))
        for path in sorted((p/"classes").rglob("*")):jar.write(path,"BOOT-INF/classes/"+str(path.relative_to(p/"classes")))
    if svc!="rest":
        with (p/"boot.log").open("w") as log: subprocess.run([j/"java","-jar",p/"app.jar"],cwd=p,stdout=log,stderr=subprocess.STDOUT,check=True)
    else:
        subprocess.run([w/"bin/jago","witness","-work",p/"w","-o",p/"facts.json",p/"app.jar","--spring.main.web-application-type=none","--spring.datasource.url=jdbc:h2:mem:ord","--spring.jpa.hibernate.ddl-auto=create-drop","--spring.flyway.enabled=false","--spring.liquibase.enabled=false"],check=True)
    subprocess.run([w/"bin/jago","sweep","-o",p/"report.json",p/"app.jar"],check=True)
