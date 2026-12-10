export S=/Volumes/Storage/worktrees/jago-jdbc-check
export PATH=$S/bin:$PATH
export JAVA_HOME=$(/usr/libexec/java_home -v 21)
export GOWORK=off
export GOCACHE=$S/gocache
export JAGO_JDBC_SCRATCH=$S/scratch
export GRADLE_USER_HOME=$S/gradle
unset JAGO_SKIP_DOCKER_TESTS JAGO_JDBC_WRITE_REFUSALS
