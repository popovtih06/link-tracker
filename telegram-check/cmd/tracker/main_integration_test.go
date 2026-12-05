//go:build integration

package main

import (
	"database/sql"
	"errors"
	"linktracker/internal/storage"
	"net/http"
	"net/http/httptest"
	"strings"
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

	db, err := storage.OpenStorage()
	if err != nil {
		t.Fatalf("не удалось подключиться к PostgreSQL: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
	})

	return db
}

func TestPostSubscriptionsReturnsConflictForDuplicate(t *testing.T) {
	db := openTestDB(t)
	handler := postSubscriptionsHandler(db, func(owner, repo string) (string, error) {
		return "test-sha", nil
	}, nil)

	const body = `{"chat_id":123,"repository_url":"https://github.com/golang/go"}`

	for i, want := range []int{http.StatusCreated, http.StatusConflict} {
		request := httptest.NewRequest(http.MethodPost, "/subscriptions", strings.NewReader(body))
		recorder := httptest.NewRecorder()
		handler(recorder, request)

		if recorder.Code != want {
			t.Fatalf("запрос %d: ожидался статус %d, получен %d, тело ответа %q",
				i+1, want, recorder.Code, recorder.Body.String())
		}
	}

	subs, err := storage.ListSubscriptions(db, 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Repository != "golang/go" || subs[0].LastSHA != "test-sha" {
		t.Fatal(errors.New("у чата 123 ожидалась подписка golang/go с SHA: test-sha"))
	}
}

func TestPostSubscriptionsStackOverflow(t *testing.T) {
	db := openTestDB(t)
	handler := postSubscriptionsHandler(db, nil, func(questionID int64) (int64, error) {
		if questionID != 12345 {
			t.Fatalf("ожидался ID вопроса 12345, получен %d", questionID)
		}
		return 98765, nil
	})

	const body = `{"chat_id":123,"repository_url":"https://stackoverflow.com/questions/12345/example-title"}`

	request := httptest.NewRequest(http.MethodPost, "/subscriptions", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	handler(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("ожидался статус %d, получен %d, тело ответа %q",
			http.StatusCreated, recorder.Code, recorder.Body.String())
	}

	subs, err := storage.ListSubscriptions(db, 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Repository != "https://stackoverflow.com/questions/12345" || subs[0].LastSHA != "98765" {
		t.Fatal(errors.New("у чата 123 ожидалась подписка https://stackoverflow.com/questions/12345 с SHA: 98765"))
	}
}
