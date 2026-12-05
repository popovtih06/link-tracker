package stackoverflow

import (
	"errors"
	"testing"
)

func TestParseQuestionURL(t *testing.T) {
	url := "https://stackoverflow.com/questions/12345/example-title"
	res, err := ParseQuestionURL(url)
	if err != nil || res != 12345 {
		t.Fatalf("для %s \nожидается %d %v\nполучено %d %v", url, 12345, nil, res, err)
	}
	url = "https://stackoverflow.com/questions/12345"
	res, err = ParseQuestionURL(url)
	if err != nil || res != 12345 {
		t.Fatalf("для %s \nожидается %d %v\nполучено %d %v", url, 12345, nil, res, err)
	}
	url = "https://stackoverflow.com/questions/-1/example-title"
	res, err = ParseQuestionURL(url)
	if err == nil || res != 0 {
		t.Fatalf("для %s \nожидается %d %v\nполучено %d %v", url, 0, errors.New("ID должен быть положительным числом"), res, err)
	}
}
