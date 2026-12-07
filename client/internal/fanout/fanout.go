// Package fanout runs a per-server function concurrently and collects results.
package fanout

import (
	"sort"
	"sync"

	"github.com/endreszabo/coredns_dynamicrecords/protocol"
)

// Result holds the outcome of a single-server operation.
type Result struct {
	Server string
	Resp   protocol.APIResponse
	Err    error
}

// Do calls fn concurrently for each address in servers. It always waits for
// all goroutines before returning. Results are sorted by server address so
// that output is stable regardless of completion order.
func Do(servers []string, fn func(addr string) (protocol.APIResponse, error)) []Result {
	ch := make(chan Result, len(servers))
	var wg sync.WaitGroup
	for _, addr := range servers {
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			resp, err := fn(a)
			ch <- Result{Server: a, Resp: resp, Err: err}
		}(addr)
	}
	wg.Wait()
	close(ch)

	results := make([]Result, 0, len(servers))
	for r := range ch {
		results = append(results, r)
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].Server < results[j].Server
	})
	return results
}
