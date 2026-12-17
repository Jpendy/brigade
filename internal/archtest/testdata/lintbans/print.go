// Logs with the log package and prints with fmt outside main: forbidigo flags both (ADR-0007).
package lintbans

import (
	"fmt"
	"log"
)

func Print() {
	log.Printf("unstructured")
	fmt.Println("unstructured")
}
