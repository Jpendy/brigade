// Reads the environment outside internal/config: forbidigo flags all three (ADR-0007).
package lintbans

import "os"

func Env() (string, bool, []string) {
	v := os.Getenv("A")
	_, ok := os.LookupEnv("B")
	all := os.Environ()
	return v, ok, all
}
