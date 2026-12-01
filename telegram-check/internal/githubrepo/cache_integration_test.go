//go:build integration

package githubrepo

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestCommitLookupWithValkey(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	container, err := testcontainers.Run(ctx, "valkey/valkey:8.1-alpine",
		testcontainers.WithExposedPorts("6379/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("6379/tcp")),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("Не удалось запустить Valkey: %v", err)
	}

	addr, err := container.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("Не удалось узнать адрес Valkey: %v", err)
	}

	lookup, err := NewCommitLookup(addr)
	t.Cleanup(lookup.Close)
	if err != nil {
		t.Fatalf("Не удалось подключиться к Valkey: %v", err)
	}

	calls := 0
	lookup.fetch = func(context.Context, string, string) (string, error) {
		calls++
		return fmt.Sprintf("sha-%d", calls), nil
	}

	assertLookup := func(owner, repo, want string) {
		t.Helper()
		got, err := lookup.Get(ctx, owner, repo)
		if err != nil || got != want {
			t.Fatalf("Для %s/%s получено %q, ошибка %v, ожидалось %q", owner, repo, got, err, want)
		}
	}
	assertLookup("golang", "go", "sha-1")
	assertLookup("Golang", "Go", "sha-1")
	assertLookup("golang", "tools", "sha-2")

	key := "linktracker:github:latest-sha:golang/go"
	ttl, err := lookup.cache.Do(ctx, lookup.cache.B().Pttl().Key(key).Build()).AsInt64()
	if err != nil || ttl <= 0 || ttl > latestCommitTTL.Milliseconds() {
		t.Fatalf("Неверное время жизни записи Valkey: %d мс, ошибка %v", ttl, err)
	}

	if err := container.Stop(ctx, nil); err != nil {
		t.Fatalf("Не удалось остановить Valkey: %v", err)
	}
	assertLookup("golang", "go", "sha-3")
}
