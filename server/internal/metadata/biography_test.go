package metadata

import "testing"

func TestBiography(t *testing.T) {
	e := newEnv(t)
	for range 2 {
		if got := e.s.Biography(ctx, "42"); got != "First paragraph.\n\nSecond paragraph." {
			t.Fatalf("biography: %q", got)
		}
	}
	if n := e.fx.count("/3/person/42"); n != 1 {
		t.Fatalf("got %d requests", n)
	}
	e.fx.set("/3/person/43", 404)
	for _, id := range []string{"43", "0", "", "../movie/42"} {
		if got := e.s.Biography(ctx, id); got != "" {
			t.Errorf("unexpected biography for %q: %q", id, got)
		}
	}
}
