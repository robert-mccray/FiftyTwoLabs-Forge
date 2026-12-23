// Command fakekubectl stands in for kubectl in the deployment tests. It records
// each call in the file calls beside it, then does what the file reply says:
// hang, fail, flood, or print the reply itself.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	self, err := os.Executable()
	if err != nil {
		os.Exit(90)
	}
	dir := filepath.Dir(self)
	calls, err := os.OpenFile(filepath.Join(dir, "calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		os.Exit(91)
	}
	fmt.Fprintln(calls, strings.Join(os.Args[1:], " "), "kuberc="+os.Getenv("KUBECTL_KUBERC"), "secret="+os.Getenv("FORGE_TEST_SECRET"))
	calls.Close()
	reply, err := os.ReadFile(filepath.Join(dir, "reply"))
	if err != nil {
		os.Exit(92)
	}
	switch string(reply) {
	case "hang":
		time.Sleep(30 * time.Second)
	case "fail":
		fmt.Fprintln(os.Stderr, "synthetic-private-detail")
		os.Exit(1)
	case "flood":
		os.Stdout.Write(bytes.Repeat([]byte(" "), 2<<20))
	default:
		os.Stdout.Write(reply)
	}
}
