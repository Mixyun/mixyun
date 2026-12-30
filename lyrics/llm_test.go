package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// llmServer answers chat completions with content, and checks the request.
func llmServer(t *testing.T, status int, content string) LLM {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string `json:"model"`
			Messages []struct{ Role, Content string }
		}
		json.NewDecoder(r.Body).Decode(&req)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" || req.Model != "m" ||
			len(req.Messages) != 2 || !strings.Contains(req.Messages[0].Content, "zh-Hant") {
			t.Errorf("request %s %v %+v", r.URL.Path, r.Header, req)
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
	}))
	t.Cleanup(srv.Close)
	return LLM{URL: srv.URL + "/v1/", Key: "k", Model: "m"}
}

func TestLLMTranslate(t *testing.T) {
	l := llmServer(t, 200, "```json\n{\"lines\":[{\"t\":\"風箏\",\"r\":\"tako\"},{\"t\":\"\",\"r\":\"\"},{\"t\":\"Hello\",\"r\":\"\"}]}\n```")
	tr, err := l.Translate(context.Background(), []string{"凧", "", "Hello"}, "zh-Hant", "ja", LLMOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []TranslatedLine{{Text: "風箏", Romanized: "tako"}, {}, {}}
	if tr.From != "ja" || tr.To != "zh-Hant" || len(tr.Lines) != 3 || tr.Lines[0] != want[0] || tr.Lines[1] != want[1] || tr.Lines[2] != want[2] {
		t.Errorf("translation = %+v", tr)
	}
	// A model that loses lines is wrong, not half right.
	if _, err := llmServer(t, 200, `{"lines":[{"t":"x"}]}`).Translate(context.Background(), []string{"a", "b"}, "zh-Hant", "", LLMOptions{}); err == nil {
		t.Error("lines lost, no error")
	}
	if _, err := llmServer(t, 429, "").Translate(context.Background(), []string{"a"}, "zh-Hant", "", LLMOptions{}); !errors.Is(err, ErrRateLimited) {
		t.Errorf("429: %v", err)
	}
}

// TestLLMMixedLine asks the model to keep the words of a mixed line that
// are in the language translated to (#14), and keeps what it answers.
func TestLLMMixedLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string }
		}
		json.NewDecoder(r.Body).Decode(&req)
		prompt := req.Messages[0].Content
		if strings.Contains(prompt, "%!") || !strings.Contains(prompt, "keeps every word already in en exactly as written") {
			t.Errorf("prompt: %s", prompt)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{
			"content": `{"lines":[{"t":"I really love you I love you so much","r":"kimi no koto ga daisuki da I love you so much"},{"t":"Taro","r":""}]}`}}}})
	}))
	defer srv.Close()
	tr, err := LLM{URL: srv.URL, Model: "m"}.Translate(context.Background(), []string{"君のことが大好きだ I love you so much", "Taro"}, "en", "ja", LLMOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.Lines[0].Text; !strings.HasSuffix(got, "I love you so much") {
		t.Errorf("the English half changed: %q", got)
	}
	// A line with only a name to translate doesn't repeat itself under it.
	if tr.Lines[1] != (TranslatedLine{}) {
		t.Errorf("a name came back as %+v", tr.Lines[1])
	}
}

// TestLLMSkipRomanization leaves out the lines in Latin letters when the
// options ask, and doesn't echo any the model sends anyway.
func TestLLMSkipRomanization(t *testing.T) {
	promptCh := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string }
		}
		json.NewDecoder(r.Body).Decode(&req)
		promptCh <- req.Messages[0].Content
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{
			"content": `{"lines":[{"t":"風箏","r":"ignored"}]}`}}}})
	}))
	defer srv.Close()
	tr, err := LLM{URL: srv.URL, Model: "m"}.Translate(context.Background(), []string{"凧"}, "zh-Hant", "ja", LLMOptions{SkipRomanization: true})
	if err != nil {
		t.Fatal(err)
	}
	prompt := <-promptCh
	if strings.Contains(prompt, `"r":`) || !strings.Contains(prompt, `{"lines":[{"t":"…"}]}`) {
		t.Errorf("prompt asks for romanization: %s", prompt)
	}
	if len(tr.Lines) != 1 || tr.Lines[0] != (TranslatedLine{Text: "風箏"}) {
		t.Errorf("translation = %+v", tr)
	}
}

// TestLLMBatchesLines sends a long song in batches at once, and puts the
// answers back in the order of its lines.
func TestLLMBatchesLines(t *testing.T) {
	lines := make([]string, 45)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	var mu sync.Mutex
	var chunks [][]string
	started := make(chan struct{}, 3)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string }
		}
		json.NewDecoder(r.Body).Decode(&req)
		var got []string
		if err := json.Unmarshal([]byte(req.Messages[1].Content), &got); err != nil {
			t.Error(err)
		}
		mu.Lock()
		chunks = append(chunks, got)
		mu.Unlock()
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		out := make([]map[string]string, len(got))
		for i, line := range got {
			out[i] = map[string]string{"t": "T " + line}
		}
		content, _ := json.Marshal(map[string]any{"lines": out})
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{
			"content": string(content)}}}})
	}))
	defer srv.Close()
	type result struct {
		tr  Translation
		err error
	}
	done := make(chan result, 1)
	go func() {
		tr, err := LLM{URL: srv.URL, Model: "m"}.Translate(context.Background(), lines, "en", "ja", LLMOptions{SkipRomanization: true})
		done <- result{tr, err}
	}()
	for i := range 3 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			unblock()
			t.Fatalf("batch %d didn't start alongside the others", i+1)
		}
	}
	unblock()
	res := <-done
	if res.err != nil {
		t.Fatal(res.err)
	}
	mu.Lock()
	var sizes []int
	for _, got := range chunks {
		sizes = append(sizes, len(got))
	}
	mu.Unlock()
	slices.Sort(sizes)
	if len(sizes) != 3 || sizes[0] != 5 || sizes[1] != 20 || sizes[2] != 20 {
		t.Errorf("batches of %v lines", sizes)
	}
	if len(res.tr.Lines) != len(lines) {
		t.Fatalf("translated %d lines of %d", len(res.tr.Lines), len(lines))
	}
	for i, line := range lines {
		if res.tr.Lines[i].Text != "T "+line {
			t.Errorf("line %d = %+v", i, res.tr.Lines[i])
		}
	}
}
