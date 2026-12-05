package storage

import (
	"database/sql"
	"errors"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Subscription struct {
	Repository string
	LastSHA    string
}

var ErrSubscriptionExists = errors.New("подписка уже существует")

func AddSubscription(db *sql.DB, chatID int64, sub Subscription) error {
	result, err := db.Exec(
		`INSERT INTO subscriptions (chat_id, repository, last_sha)
     	VALUES ($1, $2, $3)
     	ON CONFLICT (chat_id, repository) DO NOTHING`,
		chatID, sub.Repository, sub.LastSHA,
	)
	if err != nil {
		return err
	}

	added, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if added == 0 {
		return ErrSubscriptionExists
	}
	return nil
}

func ListSubscriptions(db *sql.DB, chatID int64) ([]Subscription, error) {
	rows, err := db.Query(
		"SELECT repository, last_sha FROM subscriptions WHERE chat_id = $1 ORDER BY repository",
		chatID,
	)
	if err != nil {
		return []Subscription{}, err
	}
	defer rows.Close()
	result := []Subscription{}
	for rows.Next() {
		var sub Subscription
		if err := rows.Scan(&sub.Repository, &sub.LastSHA); err != nil {
			return []Subscription{}, err
		}
		result = append(result, sub)

	}

	if err := rows.Err(); err != nil {
		return []Subscription{}, err
	}
	return result, nil
}

func RemoveSubscription(db *sql.DB, chatID int64, repository string) (bool, error) {
	result, err := db.Exec(
		"DELETE FROM subscriptions WHERE chat_id = $1 AND repository = $2",
		chatID, repository,
	)
	if err != nil {
		return false, err
	}
	countDeleted, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return (countDeleted == 1), nil
}

func UpdateSubscriptionSHA(db *sql.DB, chatID int64, repository, sha string) error {
	_, err := db.Exec(
		"UPDATE subscriptions SET last_sha = $3 WHERE chat_id = $1 AND repository = $2",
		chatID, repository, sha,
	)
	return err
}

func OpenStorage() (*sql.DB, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, errors.New("переменная DATABASE_URL не задана")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, err
	}
	err = db.Ping()
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func ListAllSubscriptions(db *sql.DB) (map[int64][]Subscription, error) {
	rows, err := db.Query(
		"SELECT chat_id, repository, last_sha FROM subscriptions ORDER BY chat_id, repository;",
	)
	if err != nil {
		return map[int64][]Subscription{}, err
	}
	defer rows.Close()
	result := make(map[int64][]Subscription)
	for rows.Next() {
		var chatID int64
		var sub Subscription
		if err := rows.Scan(&chatID, &sub.Repository, &sub.LastSHA); err != nil {
			return map[int64][]Subscription{}, err
		}
		result[chatID] = append(result[chatID], sub)
	}
	if err := rows.Err(); err != nil {
		return map[int64][]Subscription{}, err
	}
	return result, nil
}
