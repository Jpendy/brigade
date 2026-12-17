// Starts fresh contexts outside main and tests: forbidigo flags both (ADR-0007).
package lintbans

import "context"

func Fresh() (context.Context, context.Context) {
	bg := context.Background()
	todo := context.TODO()
	return bg, todo
}
