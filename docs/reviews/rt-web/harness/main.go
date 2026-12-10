// Review harness for rt/web and rt/json. It records the review
// application from real Spring and replays the same requests against
// the Go packs. It does not change the packs.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: harness record|replay|recheck|proxy|refusals|tomcat|json|probe")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "record":
		err = cmdRecord(os.Args[2:])
	case "replay":
		err = cmdReplay(os.Args[2:])
	case "recheck":
		err = cmdRecheck(os.Args[2:])
	case "proxy":
		err = cmdProxy(os.Args[2:])
	case "refusals":
		err = cmdRefusals(os.Args[2:])
	case "tomcat":
		err = cmdTomcat(os.Args[2:])
	case "json":
		err = cmdJSON(os.Args[2:])
	case "probe":
		err = cmdProbe(os.Args[2:])
	case "cycle":
		err = cmdCycle(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %s", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "harness:", err)
		os.Exit(1)
	}
}
