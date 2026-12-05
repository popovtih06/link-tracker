package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostSubscriptionsRejectsInvalidJSON(t *testing.T) {
	request := httptest.NewRequest("POST", "/subscriptions", strings.NewReader("{"))
	recorder := httptest.NewRecorder()
	postSubscriptionsHandler(nil, nil, nil)(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("ожидался статус %d, получен %d", http.StatusBadRequest, recorder.Code)
	}
}

func TestPostSubscriptionsReturnsErrorWhenGitHubFails(t *testing.T) {
	const body = `{"chat_id":123,"repository_url":"https://github.com/golang/go"}`
	request := httptest.NewRequest("POST", "/subscriptions", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	postSubscriptionsHandler(nil, func(owner, repo string) (string, error) {
		return "", errors.New("GitHub недоступен")
	}, nil)(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("ожидался статус %d, получен %d", http.StatusInternalServerError, recorder.Code)
	}
}

func TestPostSubscriptionsRejectsInvalidRepositoryURL(t *testing.T) {
	const body = `{"chat_id":123,"repository_url":"https://example.com/golang/go"}`
	request := httptest.NewRequest("POST", "/subscriptions", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	postSubscriptionsHandler(nil, func(owner, repo string) (string, error) {
		t.Error("обработчик не должен обращаться к GitHub при некорректной ссылке")
		return "", nil
	}, nil)(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("ожидался статус %d, получен %d", http.StatusBadRequest, recorder.Code)
	}
}
