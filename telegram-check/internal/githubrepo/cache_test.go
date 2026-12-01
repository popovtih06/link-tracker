package githubrepo

import (
	"context"
	"testing"
)

func TestCommitLookupFallsBackWhenValkeyIsUnavailable(t *testing.T) {
	lookup, err := NewCommitLookup("127.0.0.1:0")
	t.Cleanup(lookup.Close)
	if err == nil {
		t.Fatal("Ожидалась ошибка подключения к Valkey")
	}

	calls := 0
	lookup.fetch = func(_ context.Context, owner, repo string) (string, error) {
		calls++
		if owner != "golang" || repo != "go" {
			t.Fatalf("Получен неожиданный репозиторий %s/%s", owner, repo)
		}
		return "test-sha", nil
	}

	sha, err := lookup.Get(t.Context(), "golang", "go")
	if err != nil || sha != "test-sha" || calls != 1 {
		t.Fatalf("Получено SHA %q, ошибка %v, число запросов к GitHub %d", sha, err, calls)
	}
}
