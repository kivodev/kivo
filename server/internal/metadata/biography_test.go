package metadata

import (
	"context"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/config"
)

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

func TestBiographyLanguage(t *testing.T) {
	e := newEnv(t)
	if err := e.cfg.Update(ctx, func(s *config.Settings) error { s.MetadataLanguage = "fr"; return nil }); err != nil {
		t.Fatal(err)
	}
	r := request{provider: provTMDb, key: "/person/42?language=fr"}
	e.s.fetcher.store(ctx, r, []byte(`{"biography":"En français."}`), ttlPerson)
	if got := e.s.Biography(ctx, "42"); got != "En français." {
		t.Fatalf("localized: %q", got)
	}
	e.s.fetcher.store(ctx, r, []byte(`{"biography":" "}`), ttlPerson)
	if got := e.s.Biography(ctx, "42"); got != "First paragraph.\n\nSecond paragraph." {
		t.Fatalf("fallback: %q", got)
	}
}

func TestBiographySlowProvider(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	e.fx.hook = func(string) { <-ctx.Done() }
	if got := e.s.Biography(ctx, "42"); got != "" || ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("slow provider: %q, %v", got, ctx.Err())
	}
}
