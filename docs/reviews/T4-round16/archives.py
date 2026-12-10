from pathlib import Path

JARS = {
    "portal": "mall-portal/src/mall-portal/target/mall-portal-1.0-SNAPSHOT.jar",
    "shenyu": "shenyu/src/shenyu-admin/target/shenyu-admin.jar",
    "eladmin": "eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar",
    "mall": "mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar",
    "lite": "litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar",
    "rest": "spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar",
}

if __name__ == "__main__":
    import sys
    for service, jar in JARS.items():
        print(service, Path(sys.argv[1])/jar)
