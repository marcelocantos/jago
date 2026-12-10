#!/bin/sh
# Lists the JDK classes the model and the runtime name: the input of
# Gen.java (names.txt). Run from the repository root.
{
  grep -h -o '^  java[a-z]*/[A-Za-z0-9/$_]*:' packs/models/jdk-*.yaml | sed 's/^  //; s/:$//; s#/#.#g'
  grep -h -o 'jdkClass("[^"]*", Kind[A-Za-z]*)\|JDKClass("[^"]*")\|JDKInterface("[^"]*")\|register("java[^"]*"' rt/java/*.go | sed 's/.*("\([^"]*\)".*/\1/'
} | grep -v '^\[' | grep '\.' | sort -u
