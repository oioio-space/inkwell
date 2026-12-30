package language

import "testing"

func TestWithCacheDir(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	if s := New(root); s.store.Dir != "" {
		t.Errorf("default: cache %q, want the person's (empty)", s.store.Dir)
	}
	if s := New(root, WithCacheDir(cache)); s.store.Dir != cache {
		t.Errorf("WithCacheDir: cache %q, want %q", s.store.Dir, cache)
	}
}
