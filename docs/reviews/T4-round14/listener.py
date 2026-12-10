"""Extend the round-13 listener without altering the frozen source or service."""
from pathlib import Path
import sys
import shutil
source, output = map(Path, sys.argv[1:])
text = source.read_text().replace('name.startsWith("org.linlinjava.")', 'name.startsWith("vip.eladmin.") || name.startsWith("org.linlinjava.")')
text = text.replace('+candidate);', '+candidate+"\\t"+def.getFactoryBeanName()+"\\t"+def.getFactoryMethodName());')
marker = 'Method m = ((AbstractAspectJAdvice)a.getAdvice()).getAspectJAdviceMethod();'
addition = """
                        if (app(n) && a instanceof org.springframework.aop.PointcutAdvisor) {
                            org.springframework.aop.Pointcut p = ((org.springframework.aop.PointcutAdvisor)a).getPointcut();
                            for (Method tm : type.getDeclaredMethods()) {
                                if (p.getClassFilter().matches(type) && p.getMethodMatcher().matches(tm,type))
                                    row("matched-advice",n,tm.getName(),m.getDeclaringClass().getName()+"."+m.getName());
                            }
                        }
"""
assert marker in text
text = text.replace(marker, marker + addition)
if not list(Path("BOOT-INF/lib").glob("mybatis-spring-[0-9]*.jar")):
    text = "".join(line for line in text.splitlines(keepends=True) if "org.mybatis.spring.mapper.MapperFactoryBean" not in line)
if Path.cwd().name == "eladmin":
    for witness in ("WebSocketWitness.java", "JpaWitness.java"):
        shutil.copyfile(Path(__file__).with_name(witness), witness)
    marker = "registry.close();"
    text = text.replace(marker, "WebSocketWitness.read((org.springframework.web.context.WebApplicationContext)ctx,evidence);\n        JpaWitness.read(ctx,evidence);\n        "+marker)
output.write_text(text)
