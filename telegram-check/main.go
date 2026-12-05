package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"linktracker/internal/githubrepo"
	"linktracker/internal/stackoverflow"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

func formatID(ID int64) string {
	return strconv.FormatInt(ID, 10)
}

type RepoUpdate struct {
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
}

func formatUpdateMessage(repository, value string) string {
	if strings.HasPrefix(repository, "https://stackoverflow.com/questions/") {
		return fmt.Sprintf("Новый ответ на Stack Overflow\n%s", repository)
	}
	return fmt.Sprintf("Новый коммит в %s\nhttps://github.com/%s/commit/%s", repository, repository, value)
}

func getChangesViaHTTP(chatID int64) ([]RepoUpdate, error) {
	resp, err := storageClient.Get(trackerBaseURL() + fmt.Sprintf("/changes?chat_id=%d", chatID))
	if err != nil {
		return []RepoUpdate{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return []RepoUpdate{}, fmt.Errorf("Ошибка %d при обращении к трекеру", resp.StatusCode)
	}
	changes := make([]RepoUpdate, 0)
	err = json.NewDecoder(resp.Body).Decode(&changes)
	if err != nil {
		return []RepoUpdate{}, fmt.Errorf("Ошибка при декодировании полученного JSON")
	}
	return changes, nil
}

var storageClient = &http.Client{Timeout: 15 * time.Second}

type subscriptionsJSON struct {
	Subscriptions []string `json:"subscriptions"`
}

func listRepositoriesViaHTTP(chatID int64) ([]string, error) {
	url := trackerBaseURL() + fmt.Sprintf("/subscriptions?chat_id=%d", chatID)
	resp, err := storageClient.Get(url)
	if err != nil {
		return []string{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return []string{}, errors.New("не удалось подключится к трекеру баз данных")
	}
	var result subscriptionsJSON
	err = json.NewDecoder(resp.Body).Decode(&result)
	if err != nil {
		return []string{}, errors.New("не удалось распознать полученный JSON")
	}
	return result.Subscriptions, nil
}

func removeSubscriptionViaHTTP(chatID int64, repository string) (bool, error) {
	params := url.Values{}
	params.Set("chat_id", strconv.FormatInt(chatID, 10))
	params.Set("repository", repository)

	endpoint := trackerBaseURL() + "/subscriptions?" + params.Encode()
	req, err := http.NewRequest(http.MethodDelete, endpoint, nil)
	if err != nil {
		return false, err
	}
	resp, err := storageClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 204:
		return true, nil
	case 404:
		return false, nil
	default:
		return false, fmt.Errorf("Ошибка %d при удалении репозитория из списка", resp.StatusCode)
	}
}

type TrackRequest struct {
	ChatID        int64  `json:"chat_id"`
	RepositoryURL string `json:"repository_url"`
}

func addSubscriptionViaHTTP(chatID int64, repositoryURL string) (int, error) {
	trackRequest := TrackRequest{ChatID: chatID, RepositoryURL: repositoryURL}

	body, err := json.Marshal(trackRequest)
	if err != nil {
		return 0, err
	}

	resp, err := storageClient.Post(
		trackerBaseURL()+"/subscriptions",
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	bodyResp, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}
	message := strings.TrimSpace(string(bodyResp))

	if resp.StatusCode == http.StatusCreated {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, errors.New(message)
}

type UpdateSubscriptionSHARequest struct {
	ChatID     int64  `json:"chat_id"`
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
}

func updateSubscriptionShaViaHTTP(chatID int64, repository string, SHA string) error {
	updateRequest := UpdateSubscriptionSHARequest{ChatID: chatID, Repository: repository, SHA: SHA}

	body, err := json.Marshal(updateRequest)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(
		http.MethodPatch,
		trackerBaseURL()+"/subscriptions/sha",
		bytes.NewReader(body),
	)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := storageClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("не удалось сохранить SHA: трекер вернул HTTP %d", resp.StatusCode)
	}
	return nil

}

type ChatRepoUpdate struct {
	ChatID     int64  `json:"chat_id"`
	Repository string `json:"repository"`
	SHA        string `json:"sha"`
}

func handleChangeEvent(token string, payload []byte) error {
	var change ChatRepoUpdate
	err := json.Unmarshal(payload, &change)
	if err != nil {
		return err
	}
	if err := sendTelegramMessage(token, formatID(change.ChatID), formatUpdateMessage(change.Repository, change.SHA)); err != nil {
		return err
	}
	return updateSubscriptionShaViaHTTP(change.ChatID, change.Repository, change.SHA)
}

func consumeChanges(ctx context.Context, client *kgo.Client, token string) error {
	for {
		fetches := client.PollFetches(ctx)
		if err := fetches.Err(); err != nil {
			return err
		}

		for _, record := range fetches.Records() {
			err := handleChangeEvent(token, record.Value)
			if err != nil {
				return err
			}
			err = client.CommitRecords(ctx, record)
			if err != nil {
				return err
			}
		}
	}
}

func getAllChangesViaHTTP() ([]ChatRepoUpdate, error) {
	resp, err := storageClient.Get(trackerBaseURL() + "/changes/all")
	if err != nil {
		return []ChatRepoUpdate{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return []ChatRepoUpdate{}, fmt.Errorf("Ошибка %d при обращении к трекеру", resp.StatusCode)
	}
	changes := make([]ChatRepoUpdate, 0)
	err = json.NewDecoder(resp.Body).Decode(&changes)
	if err != nil {
		return []ChatRepoUpdate{}, fmt.Errorf("Ошибка при декодировании полученного JSON")
	}
	return changes, nil
}

func trackerBaseURL() string {
	trackerURL := os.Getenv("TRACKER_URL")
	if trackerURL == "" {
		return "http://127.0.0.1:8080"
	}
	return trackerURL
}

func runKafkaConsumer(ctx context.Context, broker, token string) {
	for ctx.Err() == nil {
		client, err := kgo.NewClient(
			kgo.SeedBrokers(broker),
			kgo.ConsumeTopics("linktracker-events"),
			kgo.ConsumerGroup("linktracker-bot"),
			kgo.DisableAutoCommit(),
		)
		if err != nil {
			fmt.Println(err)
			return
		}
		if err := consumeChanges(ctx, client, token); err != nil {
			fmt.Println("Чтение Kafka остановилось:", err)
		}
		client.Close()
		if ctx.Err() == nil {
			time.Sleep(time.Second * 2)
		}
	}
}

func main() {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	go runKafkaConsumer(context.Background(), os.Getenv("KAFKA_BROKER"), token)
	var offset int64
	for {
		updates, err := getUpdates(token, offset)
		if err != nil {
			fmt.Println(err)
			time.Sleep(2 * time.Second)
			continue
		}
		for _, update := range updates {
			fields := strings.Fields(update.Message.Txt)
			chatID := update.Message.Chat.ID
			if len(fields) == 2 && fields[0] == "/track" {
				status, err := addSubscriptionViaHTTP(chatID, fields[1])
				if err != nil {
					fmt.Println("Не удалось добавить подписку:", err)
				}

				var reply string
				switch status {
				case http.StatusCreated:
					reply = "Подписка добавлена"
				case http.StatusConflict:
					reply = "Репозиторий уже в списке"
				case http.StatusBadRequest:
					reply = "Проверь ссылку на репозиторий"
				default:
					reply = "Не удалось добавить подписку"
				}
				if err := sendTelegramMessage(token, formatID(chatID), reply); err != nil {
					fmt.Println("Не удалось отправить ответ:", err)
				}
			}

			if len(fields) == 1 && fields[0] == "/list" {
				subs, err := listRepositoriesViaHTTP(chatID)
				if err != nil {
					fmt.Println("Не удалось прочитать подписки из PostgreSQL:", err)
					if err := sendTelegramMessage(token, formatID(chatID), "Не удалось прочитать подписки"); err != nil {
						fmt.Println("Не удалось отправить ответ:", err)
					}
					offset = update.ID + 1
					continue
				}
				if len(subs) == 0 {
					if err := sendTelegramMessage(token, formatID(chatID), "Список подписок пуст"); err != nil {
						fmt.Println("Не удалось отправить ответ:", err)
					}
				} else {
					if err := sendTelegramMessage(token, formatID(chatID), strings.Join(subs, "\n")); err != nil {
						fmt.Println("Не удалось отправить ответ:", err)
					}
				}
			}

			if len(fields) == 2 && fields[0] == "/untrack" {
				strRepo := ""
				if strings.HasPrefix(fields[1], "https://stackoverflow.com/questions/") {
					questionID, err := stackoverflow.ParseQuestionURL(fields[1])
					if err != nil {
						fmt.Printf("Некорректная ссылка %s\n%v\n", fields[1], err)
						offset = update.ID + 1
						continue
					}
					strRepo = fmt.Sprintf("https://stackoverflow.com/questions/%d", questionID)
				} else {
					owner, repo, err := githubrepo.ParseRepoURL(fields[1])
					if err != nil {
						fmt.Printf("Некорректная ссылка %s\n%v\n", fields[1], err)
						offset = update.ID + 1
						continue
					}
					strRepo = owner + "/" + repo
				}
				respStr := "Репозитория нет в списке"
				respExist, err := removeSubscriptionViaHTTP(chatID, strRepo)
				if err != nil {
					fmt.Println("Не удалось удалить подписку из PostgreSQL:", err)
					if err := sendTelegramMessage(token, formatID(chatID), "Не удалось удалить подписку"); err != nil {
						fmt.Println("Не удалось отправить ответ:", err)
					}
					offset = update.ID + 1
					continue
				}
				if respExist {
					respStr = "Удалено: " + strRepo
				}

				if err := sendTelegramMessage(token, formatID(chatID), respStr); err != nil {
					fmt.Println("Не удалось отправить ответ:", err)
				}

			}

			if len(fields) == 1 && fields[0] == "/check" {
				changes, err := getChangesViaHTTP(chatID)
				if err != nil {
					fmt.Println(err)
					if err := sendTelegramMessage(token, formatID(chatID), "Не удалось проверить подписки"); err != nil {
						fmt.Println("Не удалось отправить ответ:", err)
					}
					offset = update.ID + 1
					continue
				}
				if len(changes) == 0 {
					if err := sendTelegramMessage(token, formatID(chatID), "Обновлений не обнаружено"); err != nil {
						fmt.Println("Не удалось отправить ответ:", err)
					}
					offset = update.ID + 1
					continue
				}
				for _, change := range changes {
					if err := sendTelegramMessage(token, formatID(chatID), formatUpdateMessage(change.Repository, change.SHA)); err != nil {
						fmt.Println("Не удалось отправить ответ:", err)
						continue
					}
					if err := updateSubscriptionShaViaHTTP(chatID, change.Repository, change.SHA); err != nil {
						fmt.Println("Не удалось сохранить SHA:", err)
					}
				}
			}

			offset = update.ID + 1
		}
	}
}
