package githubrepo

import "testing"

func TestParseRepoURL(t *testing.T) {
	tests := []struct {
		name      string
		rawURL    string
		wantOwner string
		wantRepo  string
		wantError bool
	}{
		{name: "ссылка на репозиторий", rawURL: "https://github.com/golang/go", wantOwner: "golang", wantRepo: "go"},
		{name: "пустая строка", wantError: true},
		{name: "некорректный URL", rawURL: "https://github.com/%zz/go", wantError: true},
		{name: "ссылка по HTTP", rawURL: "http://github.com/golang/go", wantError: true},
		{name: "другой домен", rawURL: "https://github.com.example.org/golang/go", wantError: true},
		{name: "нет имени репозитория", rawURL: "https://github.com/golang", wantError: true},
		{name: "пустое имя владельца", rawURL: "https://github.com//go", wantError: true},
		{name: "пустое имя репозитория", rawURL: "https://github.com/golang/", wantError: true},
		{name: "ссылка на задачу", rawURL: "https://github.com/golang/go/issues/42", wantError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner, repo, err := ParseRepoURL(test.rawURL)
			if (err != nil) != test.wantError || owner != test.wantOwner || repo != test.wantRepo {
				t.Fatalf("Для ссылки %q получено (%q, %q, %v). Ожидалось: владелец %q, репозиторий %q, наличие ошибки: %t",
					test.rawURL, owner, repo, err, test.wantOwner, test.wantRepo, test.wantError)
			}
		})
	}
}
