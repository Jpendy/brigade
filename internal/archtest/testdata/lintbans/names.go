// Short names used past the next line: varnamelen flags o, in and the named result n, and leaves the short names
// docs/guides/go-style.md allows (the receiver, ctx, err, ok, id, i, w, r, mu) alone. n is last used three lines after
// its declaration, so dropping max-distance (default 5) or check-return lets it through.
package lintbans

import (
	"context"
	"net/http"
	"strconv"
	"sync"
)

type Counter struct{ mu sync.Mutex }

func (c *Counter) Count(ctx context.Context, in []string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o := 0
	for i := range in {

		id, err := strconv.Atoi(in[i])
		if err != nil {
			return 0, err
		}

		o += id
	}

	_, ok := ctx.Deadline()

	if ok {
		return o, nil
	}
	return o, ctx.Err()
}

func Serve(w http.ResponseWriter, r *http.Request) {
	mu := &sync.Mutex{}
	mu.Lock()

	defer mu.Unlock()

	w.Header().Set("Path", r.URL.Path)

	_, _ = w.Write(nil)
}

func Size(items []string) (n int) {
	n = len(items)

	return n
}
