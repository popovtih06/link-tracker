//go:build integration

package storage

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestSubscriptionStorage(t *testing.T) {
	db := openTestStorage(t)

	const firstChat, secondChat, unknownChat int64 = 123, 456, 789
	goRepo := Subscription{Repository: "golang/go", LastSHA: "go-initial"}
	toolsRepo := Subscription{Repository: "golang/tools", LastSHA: "tools-initial"}
	otherChatRepo := Subscription{Repository: goRepo.Repository, LastSHA: "other-chat-initial"}

	assertSubscriptions(t, db, unknownChat, nil)

	for _, entry := range []struct {
		chatID int64
		sub    Subscription
	}{
		{firstChat, toolsRepo},
		{firstChat, goRepo},
		{secondChat, otherChatRepo},
	} {
		if err := AddSubscription(db, entry.chatID, entry.sub); err != nil {
			t.Fatalf("Не удалось добавить подписку чата %d на %s: %v", entry.chatID, entry.sub.Repository, err)
		}
	}

	duplicate := Subscription{Repository: goRepo.Repository, LastSHA: "must-not-overwrite"}
	if err := AddSubscription(db, firstChat, duplicate); !errors.Is(err, ErrSubscriptionExists) {
		t.Fatalf("При добавлении дубликата получена ошибка %v, ожидалась %v", err, ErrSubscriptionExists)
	}
	assertSubscriptions(t, db, firstChat, []Subscription{goRepo, toolsRepo})
	assertSubscriptions(t, db, secondChat, []Subscription{otherChatRepo})

	if err := UpdateSubscriptionSHA(db, firstChat, goRepo.Repository, "go-updated"); err != nil {
		t.Fatalf("Не удалось обновить последний SHA: %v", err)
	}
	goRepo.LastSHA = "go-updated"
	assertSubscriptions(t, db, firstChat, []Subscription{goRepo, toolsRepo})
	assertSubscriptions(t, db, secondChat, []Subscription{otherChatRepo})

	if removed, err := RemoveSubscription(db, firstChat, goRepo.Repository); err != nil || !removed {
		t.Fatalf("При удалении подписки получено (%t, %v), ожидалось (true, nil)", removed, err)
	}
	if removed, err := RemoveSubscription(db, firstChat, goRepo.Repository); err != nil || removed {
		t.Fatalf("При удалении отсутствующей подписки получено (%t, %v), ожидалось (false, nil)", removed, err)
	}

	all, err := ListAllSubscriptions(db)
	if err != nil {
		t.Fatalf("Не удалось получить все подписки: %v", err)
	}
	want := map[int64][]Subscription{
		firstChat:  {toolsRepo},
		secondChat: {otherChatRepo},
	}
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("Все подписки: получено %#v, ожидалось %#v", all, want)
	}
}

func openTestStorage(t *testing.T) *sql.DB {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	container, err := postgres.Run(ctx, "postgres:16",
		postgres.WithDatabase("linktracker_test"),
		postgres.WithUsername("linktracker_test"),
		postgres.WithPassword("test-password"),
		postgres.WithInitScripts("../../schema.sql"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("Не удалось запустить контейнер PostgreSQL: %v", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("Не удалось получить строку подключения к PostgreSQL: %v", err)
	}

	t.Setenv("DATABASE_URL", dsn)
	db, err := OpenStorage()
	if err != nil {
		t.Fatalf("Не удалось подключиться к тестовой базе: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Не удалось закрыть подключение к тестовой базе: %v", err)
		}
	})
	return db
}

func assertSubscriptions(t *testing.T, db *sql.DB, chatID int64, want []Subscription) {
	t.Helper()

	got, err := ListSubscriptions(db, chatID)
	if err != nil {
		t.Fatalf("Не удалось получить подписки чата %d: %v", chatID, err)
	}
	if len(got) != len(want) || (len(got) > 0 && !reflect.DeepEqual(got, want)) {
		t.Fatalf("Подписки чата %d: получено %#v, ожидалось %#v", chatID, got, want)
	}
}
