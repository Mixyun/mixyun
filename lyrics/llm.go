package lyrics

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// llmTimeout bounds a translation by a language model, which writes each
// batch of lines before it answers.
const llmTimeout = time.Minute

// llmBatchLines and llmParallel split a song into batches the model
// translates at once, so a long song waits for its slowest batch rather
// than for every line in one answer.
const llmBatchLines, llmParallel = 20, 3

// LLM translates lyrics with a language model the user chose, on a server
// that speaks OpenAI's chat completions, as OpenAI, DeepSeek, OpenRouter,
// Ollama and LM Studio do.
type LLM struct {
	HTTP *http.Client
	// URL is the server's base URL, as "https://api.openai.com/v1", or
	// its whole endpoint, ending in /chat/completions.
	URL, Key, Model string
}

// LLMOptions are how LLM.Translate translates.
type LLMOptions struct {
	// SkipRomanization asks for the translation alone, without the lines
	// in Latin letters: for lyrics MixMusic romanizes on the computer, or
	// whose romanization it doesn't show.
	SkipRomanization bool
}

// llmPrompt tells the model what to write.
func llmPrompt(to string, romanize bool) string {
	prompt := `You translate song lyrics. The user sends a JSON array of lines. `
	if romanize {
		prompt += `Answer with JSON only, {"lines":[{"t":"…","r":"…"}]}, one object per line, in order, as many as were sent. `
	} else {
		prompt += `Answer with JSON only, {"lines":[{"t":"…"}]}, one object per line, in order, as many as were sent. `
	}
	prompt += `"t" is the line translated into the language ` + to + `, faithful to its meaning and its tone, as a singer would say it. ` +
		`A line that mixes languages keeps every word already in ` + to + ` exactly as written, in its script and its place, ` +
		`and only the rest is translated, in the line's order and with its punctuation. ` +
		`"t" is "" for a blank line or one with nothing to translate.`
	if romanize {
		prompt += ` "r" is the line in Latin letters, by the usual romanization of its language ` +
			`(romaji, pinyin, Revised Romanization…), its words in Latin letters as they are; "" for a line in Latin letters already.`
	}
	return prompt
}

// Translate translates lines of lyrics into the language to, a code as
// "en" or "zh-Hant", and romanizes them unless opts skip it. from is their
// language, "" when unknown, which the model tells for itself.
//
// Lines are sent in batches of llmBatchLines, llmParallel at a time, and
// put back in their order: a song waits for its slowest batch, not for the
// whole song in one answer.
func (l LLM) Translate(ctx context.Context, lines []string, to, from string, opts LLMOptions) (Translation, error) {
	t := Translation{From: from, To: to, Lines: make([]TranslatedLine, len(lines))}
	if strings.TrimSpace(strings.Join(lines, "")) == "" {
		return t, nil
	}
	romanize := !opts.SkipRomanization
	chunks := (len(lines) + llmBatchLines - 1) / llmBatchLines
	results := make([][]TranslatedLine, chunks)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, llmParallel)
	var firstErr error
	var errOnce sync.Once
	var wg sync.WaitGroup
	for i := range chunks {
		start, end := i*llmBatchLines, min((i+1)*llmBatchLines, len(lines))
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			got, err := l.translateChunk(ctx, lines[start:end], to, romanize)
			if err != nil {
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
				return
			}
			results[i] = got
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return Translation{}, firstErr
	}
	if err := ctx.Err(); err != nil {
		return Translation{}, err
	}
	for i, part := range results {
		copy(t.Lines[i*llmBatchLines:], part)
	}
	return t, nil
}

// translateChunk translates at most llmBatchLines lines in one request.
func (l LLM) translateChunk(ctx context.Context, lines []string, to string, romanize bool) ([]TranslatedLine, error) {
	sent, err := json.Marshal(lines)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{
		"model":       l.Model,
		"temperature": 0.3,
		"messages": []map[string]string{
			{"role": "system", "content": llmPrompt(to, romanize)},
			{"role": "user", "content": string(sent)},
		},
	})
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(l.URL, "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if l.Key != "" {
		req.Header.Set("Authorization", "Bearer "+l.Key)
	}
	client := http.Client{Timeout: llmTimeout}
	if l.HTTP != nil {
		client = *l.HTTP
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		if res.StatusCode == http.StatusTooManyRequests {
			return nil, fmt.Errorf("%w: HTTP 429: %s", ErrRateLimited, msg)
		}
		return nil, fmt.Errorf("HTTP %d: %s", res.StatusCode, msg)
	}
	var ans struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&ans); err != nil {
		return nil, err
	}
	if len(ans.Choices) == 0 {
		return nil, fmt.Errorf("the model answered nothing")
	}
	content := ans.Choices[0].Message.Content
	// Models wrap JSON in code fences or words: the object is between its braces.
	start, end := strings.Index(content, "{"), strings.LastIndex(content, "}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("the model answered no JSON")
	}
	var got struct {
		Lines []struct {
			T string `json:"t"`
			R string `json:"r"`
		} `json:"lines"`
	}
	if err := json.Unmarshal([]byte(content[start:end+1]), &got); err != nil {
		return nil, fmt.Errorf("the model's JSON: %w", err)
	}
	if len(got.Lines) != len(lines) {
		return nil, fmt.Errorf("the model translated %d lines of %d", len(got.Lines), len(lines))
	}
	out := make([]TranslatedLine, len(lines))
	for i, g := range got.Lines {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		if !same(g.T, lines[i]) {
			out[i].Text = strings.TrimSpace(g.T)
		}
		if romanize && !same(g.R, lines[i]) {
			out[i].Romanized = strings.TrimSpace(g.R)
		}
	}
	return out, nil
}
