#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# The fixture's build identity: the SHA-256 of its jar. Stands of the
# fixture name it as their identity command, as a stand of a binary jago
# built names the binary with --jago.identity.
set -euo pipefail
shasum -a 256 "${1:?usage: jar-identity.sh JAR}" | cut -d ' ' -f 1
