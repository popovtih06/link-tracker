//go:build integration

package storage

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	container, err := postgres.Run(
		t.Context(),
		"postgres:16",
		postgres.BasicWaitStrategies(),
		postgres.WithInitScripts("../../schema.sql"),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("не удалось запустить PostgreSQL: %v", err)
	}

	dsn, err := container.ConnectionString(t.Context(), "sslmode=disable")
	if err != nil {
		t.Fatalf("не удалось получить адрес PostgreSQL: %v", err)
	}
	t.Setenv("DATABASE_URL", dsn)

	db, err := OpenStorage()
	if err != nil {
		t.Fatalf("не удалось подключиться к PostgreSQL: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
	})

	return db
}

func TestAddSubscription(t *testing.T) {
	db := openTestDB(t)

	err := AddSubscription(db, 123, Subscription{Repository: "golang/go", LastSHA: "test-sha"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := ListAllSubscriptions(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatal(errors.New("В базе данных должен находится только один экземпляр"))
	}
	sub, ok := list[123]
	if !ok || len(sub) != 1 || sub[0].Repository != "golang/go" || sub[0].LastSHA != "test-sha" {
		t.Fatal(errors.New("Не найден ключ chatID: 123 или хранятся некорректные подписки"))
	}

	err = AddSubscription(db, 123, Subscription{Repository: "golang/go", LastSHA: "test-sha"})
	if !errors.Is(err, ErrSubscriptionExists) {
		t.Fatalf("ожидалась ErrSubscriptionExists, получено %v", err)
	}

	list, err = ListAllSubscriptions(db)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(list[123]); got != 1 {
		t.Fatalf("после попытки добавить дубликат у чата 123 должна остаться одна подписка, получено %d", got)
	}

}

func TestUpdateSubscriptionSHA(t *testing.T) {
	db := openTestDB(t)
	err := AddSubscription(db, 123, Subscription{Repository: "golang/go", LastSHA: "old-sha"})
	if err != nil {
		t.Fatal(err)
	}
	err = UpdateSubscriptionSHA(db, 123, "golang/go", "new-sha")
	if err != nil {
		t.Fatal(err)
	}
	subs, err := ListSubscriptions(db, 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Repository != "golang/go" || subs[0].LastSHA != "new-sha" {
		t.Fatal(errors.New("у чата 123 ожидалась подписка golang/go с SHA: new-sha"))
	}
}

func TestRemoveSubscription(t *testing.T) {
	db := openTestDB(t)
	err := AddSubscription(db, 123, Subscription{Repository: "golang/go", LastSHA: "test-sha"})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := RemoveSubscription(db, 123, "golang/go")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("ожидалось что подписка будет удалена")
	}
	subs, err := ListSubscriptions(db, 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 0 {
		t.Fatalf("после удаления ожидался пустой список подписок, получено %v", subs)
	}
	ok, err = RemoveSubscription(db, 123, "golang/go")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("такой подписки нету в репозитории, она не может быть удалена")
	}
}

func TestRemoveSubscriptionKeepsOtherChat(t *testing.T) {
	db := openTestDB(t)
	err := AddSubscription(db, 123, Subscription{Repository: "golang/go", LastSHA: "test-sha"})
	if err != nil {
		t.Fatal(err)
	}
	err = AddSubscription(db, 456, Subscription{Repository: "golang/go", LastSHA: "test-sha"})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := RemoveSubscription(db, 123, "golang/go")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("ожидалось что подписка у чата 123 будет удалена")
	}
	subs, err := ListSubscriptions(db, 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 0 {
		t.Fatalf("после удаления ожидался пустой список подписок, получено %v", subs)
	}
	subs, err = ListSubscriptions(db, 456)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Repository != "golang/go" || subs[0].LastSHA != "test-sha" {
		t.Fatal(errors.New("у чата 456 ожидалась подписка golang/go с SHA: test-sha"))
	}
}
