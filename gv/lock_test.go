package gv_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/svg"
)

// Graphviz's WebAssembly module is one for the process and not safe for
// concurrent use; gv holds its own lock, so a host may draw DOT from
// several goroutines at once and get what one at a time gives.
func TestConcurrentDraws(t *testing.T) {
	src := read(t, "flow.dot")
	ctx := context.Background()
	one, err := gv.Draw(ctx, src, gv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := render(t, one.Scene)
	var wg sync.WaitGroup
	got := make([]string, 8)
	errs := make([]error, 8)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := gv.Engine{}
			s, err := e.Parse(ctx, src)
			if err == nil {
				err = e.Layout(ctx, s, nil)
			}
			if err != nil {
				errs[i] = err
				return
			}
			d, err := gv.Draw(ctx, src, gv.Options{})
			if err != nil {
				errs[i] = err
				return
			}
			var b strings.Builder
			if err := svg.Render(&b, d.Scene, svg.Options{}); err != nil {
				errs[i] = err
				return
			}
			got[i] = b.String()
		}()
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: %v", i, errs[i])
		}
		if got[i] != want {
			t.Errorf("goroutine %d drew differently", i)
		}
	}
}

// A cancelled context stops DOT work before it reaches Graphviz.
func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gv.Draw(ctx, read(t, "flow.dot"), gv.Options{}); err == nil {
		t.Error("drawn with a cancelled context")
	}
}

func render(t *testing.T, s *scene.Scene) string {
	t.Helper()
	var b strings.Builder
	if err := svg.Render(&b, s, svg.Options{}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
