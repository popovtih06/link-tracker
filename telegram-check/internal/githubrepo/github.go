package githubrepo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Commit struct {
	SHA string `json:"sha"`
}

func ParseRepoURL(rawURL string) (owner, repo string, err error) {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return "", "", err
	}
	if parsedURL.Scheme != "https" {
		return "", "", errors.New("ожидается https")
	}
	if parsedURL.Host != "github.com" {
		return "", "", errors.New("ожидается хост github.com")
	}
	splitPath := strings.Split(parsedURL.Path, "/")
	if len(splitPath) == 3 && len(splitPath[0]) == 0 && len(splitPath[1]) > 0 && len(splitPath[2]) > 0 {
		return splitPath[1], splitPath[2], nil
	}
	return "", "", errors.New("ошибка в path")
}

var githubClient = &http.Client{Timeout: 10 * time.Second}

func getLatestCommitSHA(ctx context.Context, owner, repo string) (string, error) {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return "", errors.New("переменная GITHUB_TOKEN не задана")
	}

	endpoint := fmt.Sprintf(
		"https://api.github.com/repos/%s/%s/commits?per_page=1",
		url.PathEscape(owner), url.PathEscape(repo),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}

	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := githubClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	fmt.Println("GitHub:", resp.StatusCode)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Ошибка %d при обращении к репозиторию", resp.StatusCode)

	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	commits := make([]Commit, 0)
	err = json.Unmarshal(body, &commits)
	if err != nil {
		return "", err
	}
	if len(commits) == 0 {
		return "", errors.New("Список коммитов пуст")
	}
	return commits[0].SHA, nil
}
