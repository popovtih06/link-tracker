package stackoverflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type answer struct {
	ID int64 `json:"answer_id"`
}

type answersResponse struct {
	Items []answer `json:"items"`
}

func ParseQuestionURL(rawURL string) (int64, error) {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return 0, err
	}
	if parsedURL.Scheme != "https" {
		return 0, errors.New("ожидается https")
	}
	if parsedURL.Host != "stackoverflow.com" {
		return 0, errors.New("ожидается хост stackoverflow.com")
	}
	splitPath := strings.Split(parsedURL.Path, "/")
	if len(splitPath) != 3 && len(splitPath) != 4 {
		return 0, errors.New("некорректная длина пути")
	}
	if splitPath[1] != "questions" {
		return 0, errors.New("ожидается ссылка на вопрос")
	}
	id, err := strconv.ParseInt(splitPath[2], 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("ID должен быть положительным числом")
	}
	return id, nil
}

func GetLatestAnswerID(questionID int64) (int64, error) {
	endpoint := fmt.Sprintf(
		"https://api.stackexchange.com/2.3/questions/%d/answers?site=stackoverflow&sort=creation&order=desc&pagesize=1",
		questionID,
	)
	resp, err := http.Get(endpoint)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("Stack Exchange API вернул HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}
	var data answersResponse
	err = json.Unmarshal(body, &data)
	if err != nil || len(data.Items) == 0 {
		return 0, err
	}
	return data.Items[0].ID, nil

}
