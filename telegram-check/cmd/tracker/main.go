package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"linktracker/internal/githubrepo"
	"linktracker/internal/storage"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type SubscriptionsResponse struct {
	ChatID        int64    `json:"chat_id"`
	Subscriptions []string `json:"subscriptions"`
}

type TrackRequest struct {
	ChatID        int64  `json:"chat_id"`
	RepositoryURL string `json:"repository_url"`
}

type RepoUpdate struct {
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
}

type UpdateSubscriptionSHARequest struct {
	ChatID     int64  `json:"chat_id"`
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
}

type ChatRepoUpdate struct {
	ChatID     int64  `json:"chat_id"`
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
}

func publishChange(ctx context.Context, client *kgo.Client, change ChatRepoUpdate) error {
	changeRepo, err := json.Marshal(change)
	if err != nil {
		return err
	}
	record := &kgo.Record{
		Topic: "linktracker-events",
		Value: changeRepo,
	}
	return client.ProduceSync(ctx, record).FirstErr()
}

func findAllChanges(ctx context.Context, db *sql.DB, lookup *githubrepo.CommitLookup) ([]ChatRepoUpdate, error) {
	allSubs, err := storage.ListAllSubscriptions(db)
	if err != nil {
		return []ChatRepoUpdate{}, err
	}
	updates := make([]ChatRepoUpdate, 0)
	for chatID, subs := range allSubs {
		for _, sub := range subs {
			owner, repo, _ := strings.Cut(sub.Repository, "/")
			sha, err := lookup.Get(ctx, owner, repo)
			if err != nil {
				fmt.Printf("Ошибка доступа к репозиторию %s/%s\n", owner, repo)
				fmt.Println(err)
				continue
			}
			if sha != sub.LastSHA {
				chatRepoUpdate := ChatRepoUpdate{ChatID: chatID, Repository: owner + "/" + repo, SHA: sha}
				updates = append(updates, chatRepoUpdate)
			}
		}
	}
	return updates, nil
}

func publishChangesOnce(db *sql.DB, client *kgo.Client, lookup *githubrepo.CommitLookup) {
	changes, err := findAllChanges(context.Background(), db, lookup)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, change := range changes {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = publishChange(ctx, client, change)
		cancel()
		if err != nil {
			fmt.Println(err)
			continue
		}
	}
}

func main() {
	db, err := storage.OpenStorage()
	if err != nil {
		fmt.Println("Не удалось подключиться к PostgreSQL:", err)
		return
	}
	defer db.Close()

	addr := os.Getenv("TRACKER_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	broker := os.Getenv("KAFKA_BROKER")
	client, err := kgo.NewClient(kgo.SeedBrokers(broker))
	if err != nil {
		fmt.Println(err)
		return
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = client.Ping(ctx)
	if err != nil {
		fmt.Println("Не удалось подключиться к Kafka", err)
		return
	}
	fmt.Println("Kafka подключена")

	lookup, err := githubrepo.NewCommitLookup(os.Getenv("VALKEY_ADDR"))
	if err != nil {
		fmt.Println("Valkey недоступен при запуске. Трекер продолжит обращаться к GitHub:", err)
	}
	defer lookup.Close()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /subscriptions", func(w http.ResponseWriter, r *http.Request) {
		rawChatID := r.URL.Query().Get("chat_id")
		chatID, err := strconv.ParseInt(rawChatID, 10, 64)
		if err != nil {
			http.Error(w, "ожидается числовой chat_id", http.StatusBadRequest)
			return
		}
		subs, err := storage.ListSubscriptions(db, chatID)
		if err != nil {
			fmt.Println("Не удалось прочитать подписки:", err)
			http.Error(w, "не удалось прочитать подписки", http.StatusInternalServerError)
			return
		}
		listStringsSubs := make([]string, 0)
		for _, sub := range subs {
			listStringsSubs = append(listStringsSubs, sub.Repository)
		}

		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(SubscriptionsResponse{ChatID: chatID, Subscriptions: listStringsSubs})
		if err != nil {
			fmt.Println("Не удалось записать JSON-ответ:", err)
		}
	})

	mux.HandleFunc("DELETE /subscriptions", func(w http.ResponseWriter, r *http.Request) {
		rawChatID := r.URL.Query().Get("chat_id")
		chatID, err := strconv.ParseInt(rawChatID, 10, 64)
		if err != nil {
			http.Error(w, "ожидается числовой chat_id", http.StatusBadRequest)
			return
		}

		repository := r.URL.Query().Get("repository")

		removed, err := storage.RemoveSubscription(db, chatID, repository)
		if err != nil {
			fmt.Println("Не удалось удалить подписку:", err)
			http.Error(w, "Не удалось удалить подписку", http.StatusInternalServerError)
			return
		}
		if removed {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	mux.HandleFunc("POST /subscriptions", func(w http.ResponseWriter, r *http.Request) {
		var request TrackRequest
		err := json.NewDecoder(r.Body).Decode(&request)
		if err != nil || request.ChatID == 0 || len(request.RepositoryURL) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		owner, repo, err := githubrepo.ParseRepoURL(request.RepositoryURL)
		if err != nil {
			http.Error(w, "Не удалось удалить прочитать путь репозитория", http.StatusBadRequest)
			return
		}
		sha, err := lookup.Get(r.Context(), owner, repo)
		if err != nil {
			http.Error(w, "Не удалось получить из github sha последнего коммита", http.StatusInternalServerError)
			return
		}
		sub := storage.Subscription{Repository: owner + "/" + repo, LastSHA: sha}
		err = storage.AddSubscription(db, request.ChatID, sub)
		if errors.Is(err, storage.ErrSubscriptionExists) {
			http.Error(w, "Репозиторий уже в списке", http.StatusConflict)
			return
		}

		if err != nil {
			http.Error(w, "Не удалось добавить подписку в базу данных", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})

	mux.HandleFunc("GET /changes", func(w http.ResponseWriter, r *http.Request) {
		rawChatID := r.URL.Query().Get("chat_id")
		chatID, err := strconv.ParseInt(rawChatID, 10, 64)
		if err != nil {
			http.Error(w, "ожидается числовой chat_id", http.StatusBadRequest)
			return
		}
		subs, err := storage.ListSubscriptions(db, chatID)
		if err != nil {
			fmt.Printf("не удалось получить подписки чата chatID: %s", rawChatID)
			fmt.Println(err)
			http.Error(w, "не удалось получить подписки этого чата", http.StatusInternalServerError)
			return
		}
		updates := make([]RepoUpdate, 0)
		for _, sub := range subs {
			owner, repo, _ := strings.Cut(sub.Repository, "/")
			sha, err := lookup.Get(r.Context(), owner, repo)
			if err != nil {
				fmt.Printf("Ошибка доступа к репозиторию %s/%s\n", owner, repo)
				fmt.Println(err)
				http.Error(w, "Ошибка доступа к репозиторию", http.StatusBadGateway)
				return
			}
			if sha != sub.LastSHA {
				repoUpdate := RepoUpdate{Repository: owner + "/" + repo, SHA: sha}
				updates = append(updates, repoUpdate)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(updates)
		if err != nil {
			fmt.Println("Не удалось записать JSON-ответ:", err)
		}

	})

	mux.HandleFunc("PATCH /subscriptions/sha", func(w http.ResponseWriter, r *http.Request) {
		var request UpdateSubscriptionSHARequest
		err := json.NewDecoder(r.Body).Decode(&request)
		if err != nil {
			http.Error(w, "не удалось декодировать полученный JSON", http.StatusBadRequest)
			return
		}
		if request.ChatID == 0 || len(request.Repository) == 0 || len(request.SHA) == 0 {
			http.Error(w, "поля полученного JSON некорректны", http.StatusBadRequest)
			return
		}
		err = storage.UpdateSubscriptionSHA(db, request.ChatID, request.Repository, request.SHA)
		if err != nil {
			fmt.Println(err)
			http.Error(w, "ошибка при обновлении SHA репозитория", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /changes/all", func(w http.ResponseWriter, r *http.Request) {
		changes, err := findAllChanges(r.Context(), db, lookup)
		if err != nil {
			fmt.Println("не удалось получить из базы данных подписки всех чатов")
			fmt.Println(err)
			http.Error(w, "не удалось получить из базы данных подписки всех чатов", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(changes)
		if err != nil {
			fmt.Println("Не удалось записать JSON-ответ:", err)
		}
	})

	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			publishChangesOnce(db, client, lookup)
		}
	}()

	fmt.Println("Сервер запущен на " + addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Println("Ошибка сервера:", err)
	}
}
