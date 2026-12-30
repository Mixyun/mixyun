package gitsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The errors of a repository a sync can't go through.
var (
	// ErrPublic is a repository anyone can read: the library and the
	// history would be published.
	ErrPublic = errors.New("gitsync: the repository is public")
	// ErrBadToken is a token GitHub doesn't take: wrong, expired or
	// revoked.
	ErrBadToken = errors.New("gitsync: GitHub doesn't take the token")
	// ErrNoRepo is a repository that doesn't exist, or that the token
	// can't see.
	ErrNoRepo = errors.New("gitsync: no such repository, or the token can't reach it")
	// ErrForbidden is a token that can't write the repository's contents.
	ErrForbidden = errors.New("gitsync: the token can't write the repository")
	// ErrMoved is a branch another computer moved since the sync read it:
	// the sync reads it again, and merges.
	ErrMoved = errors.New("gitsync: the repository changed meanwhile")
	// ErrTooBig is a repository whose tree GitHub sends only in part.
	ErrTooBig = errors.New("gitsync: the repository holds too many files")
)

// APIError is an answer of GitHub's API that isn't one of the errors
// above.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("gitsync: GitHub answered %d: %s", e.Status, e.Message)
}

// Head is the commit a branch points at: none, of an empty repository,
// has an empty SHA.
type Head struct {
	SHA  string
	Tree string
	Time time.Time
}

// Entry is a file of a commit's tree. Type is "blob" for a file, and
// "commit" for a submodule, which syncs leave as they are.
type Entry struct {
	Path string
	Mode string
	Type string
	SHA  string
}

// Remote is the repository a sync goes through.
type Remote interface {
	// ID names the repository, so that the copy of the last sync isn't
	// taken for one of another.
	ID() string
	// Head returns the commit the branch points at, which is empty in an
	// empty repository.
	Head(ctx context.Context) (Head, error)
	// Tree returns the files of the commit h.
	Tree(ctx context.Context, h Head) ([]Entry, error)
	// Blob returns the bytes of the file named sha.
	Blob(ctx context.Context, sha string) ([]byte, error)
	// Push commits the files tree as a child of parent, the new ones'
	// bytes in blobs by their SHA, and moves the branch to it, or fails
	// with ErrMoved where the branch no longer points at parent.
	Push(ctx context.Context, parent Head, tree []Entry, blobs map[string][]byte, message string) (Head, error)
}

// GitHub is a repository on GitHub, reached through its REST API with a
// token: a fine-grained one, limited to the repository, with Contents
// read and write, does.
type GitHub struct {
	Owner, Name string
	Token       string
	// API is the API's address, GitHub's when empty: tests fake it.
	API string
	// Client sends the requests, http.DefaultClient when nil.
	Client *http.Client
}

// repoRe matches an owner/name of GitHub.
var repoRe = regexp.MustCompile(`^([A-Za-z0-9](?:[A-Za-z0-9-]{0,38}))/([A-Za-z0-9._-]{1,100})$`)

// ParseRepo reads a repository as the user writes it: owner/name, or its
// address on GitHub.
func ParseRepo(s string) (owner, name string, ok bool) {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, prefix)
	}
	s = strings.TrimPrefix(s, "www.")
	s = strings.TrimPrefix(s, "github.com/")
	s = strings.TrimPrefix(s, "git@github.com:")
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	m := repoRe.FindStringSubmatch(s)
	if m == nil || m[2] == "." || m[2] == ".." {
		return "", "", false
	}
	return m[1], m[2], true
}

// ID names the repository.
func (g *GitHub) ID() string { return "github.com/" + strings.ToLower(g.Owner+"/"+g.Name) }

// readme is the README a sync starts an empty repository with: GitHub's
// API writes no commit to a repository without one.
const readme = `# MixYun sync

MixYun keeps the library, the settings and the history of your computers
in step through this repository. Keep it private: it holds what you
played.

Each commit is a sync from one computer. To go back to an earlier state,
revert the commits after it; the next sync takes it in.
`

// ReadmeFile is the README's path, which syncs leave as they find it.
const ReadmeFile = "README.md"

// Head returns the commit the default branch points at, and checks that
// the repository is private.
func (g *GitHub) Head(ctx context.Context) (Head, error) {
	branch, err := g.branch(ctx)
	if err != nil {
		return Head{}, err
	}
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	err = g.call(ctx, "GET", g.repo("git/ref/heads/"+url.PathEscape(branch)), nil, &ref)
	var ae *APIError
	if errors.Is(err, ErrNoRepo) || errors.As(err, &ae) && ae.Status == http.StatusConflict {
		// An empty repository has no branch yet.
		return Head{}, nil
	}
	if err != nil {
		return Head{}, err
	}
	return g.commit(ctx, ref.Object.SHA)
}

// branch returns the repository's default branch, once it checked that
// the repository is private.
func (g *GitHub) branch(ctx context.Context) (string, error) {
	var repo struct {
		Private       bool   `json:"private"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := g.call(ctx, "GET", g.repo(""), nil, &repo); err != nil {
		return "", err
	}
	if !repo.Private {
		return "", ErrPublic
	}
	if repo.DefaultBranch == "" {
		return "main", nil
	}
	return repo.DefaultBranch, nil
}

func (g *GitHub) commit(ctx context.Context, sha string) (Head, error) {
	var c struct {
		SHA  string `json:"sha"`
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	}
	if err := g.call(ctx, "GET", g.repo("git/commits/"+sha), nil, &c); err != nil {
		return Head{}, err
	}
	return Head{SHA: c.SHA, Tree: c.Tree.SHA, Time: c.Committer.Date}, nil
}

// Tree returns the files of the commit h.
func (g *GitHub) Tree(ctx context.Context, h Head) ([]Entry, error) {
	if h.Tree == "" {
		return nil, nil
	}
	var t struct {
		Tree []struct {
			Path string `json:"path"`
			Mode string `json:"mode"`
			Type string `json:"type"`
			SHA  string `json:"sha"`
		} `json:"tree"`
		Truncated bool `json:"truncated"`
	}
	if err := g.call(ctx, "GET", g.repo("git/trees/"+h.Tree+"?recursive=1"), nil, &t); err != nil {
		return nil, err
	}
	if t.Truncated {
		return nil, ErrTooBig
	}
	var out []Entry
	for _, e := range t.Tree {
		if e.Type == "tree" {
			continue
		}
		out = append(out, Entry{Path: e.Path, Mode: e.Mode, Type: e.Type, SHA: e.SHA})
	}
	return out, nil
}

// Blob returns the bytes of the file named sha.
func (g *GitHub) Blob(ctx context.Context, sha string) ([]byte, error) {
	var b struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := g.call(ctx, "GET", g.repo("git/blobs/"+sha), nil, &b); err != nil {
		return nil, err
	}
	if b.Encoding != "base64" {
		return []byte(b.Content), nil
	}
	data, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(b.Content))
	if err != nil {
		return nil, fmt.Errorf("gitsync: the blob %s doesn't read: %w", sha, err)
	}
	return data, nil
}

// Push commits tree as a child of parent, and moves the branch to it. In
// an empty repository, it first commits the README, which GitHub's API
// needs.
func (g *GitHub) Push(ctx context.Context, parent Head, tree []Entry, blobs map[string][]byte, message string) (Head, error) {
	branch, err := g.branch(ctx)
	if err != nil {
		return Head{}, err
	}
	if parent.SHA == "" {
		if parent, err = g.start(ctx, branch); err != nil {
			return Head{}, err
		}
	}
	for _, sha := range sortedKeys(blobs) {
		var out struct {
			SHA string `json:"sha"`
		}
		in := map[string]string{"content": base64.StdEncoding.EncodeToString(blobs[sha]), "encoding": "base64"}
		if err := g.call(ctx, "POST", g.repo("git/blobs"), in, &out); err != nil {
			return Head{}, err
		}
		if out.SHA != sha {
			return Head{}, fmt.Errorf("gitsync: GitHub named a file %s, not %s", out.SHA, sha)
		}
	}
	type treeEntry struct {
		Path string `json:"path"`
		Mode string `json:"mode"`
		Type string `json:"type"`
		SHA  string `json:"sha"`
	}
	entries := make([]treeEntry, 0, len(tree))
	for _, e := range tree {
		mode, typ := e.Mode, e.Type
		if typ == "" {
			typ = "blob"
		}
		if mode == "" {
			mode = "100644"
		}
		entries = append(entries, treeEntry{e.Path, mode, typ, e.SHA})
	}
	var t struct {
		SHA string `json:"sha"`
	}
	if err := g.call(ctx, "POST", g.repo("git/trees"), map[string]any{"tree": entries}, &t); err != nil {
		return Head{}, err
	}
	var c struct {
		SHA string `json:"sha"`
	}
	in := map[string]any{"message": message, "tree": t.SHA, "parents": []string{parent.SHA}}
	if err := g.call(ctx, "POST", g.repo("git/commits"), in, &c); err != nil {
		return Head{}, err
	}
	err = g.call(ctx, "PATCH", g.repo("git/refs/heads/"+url.PathEscape(branch)), map[string]any{"sha": c.SHA, "force": false}, nil)
	var ae *APIError
	if errors.As(err, &ae) && (ae.Status == http.StatusUnprocessableEntity || ae.Status == http.StatusConflict) {
		return Head{}, ErrMoved
	}
	if err != nil {
		return Head{}, err
	}
	return g.commit(ctx, c.SHA)
}

// start commits the README to an empty repository, through the contents
// API, which works where the Git Data API doesn't yet.
func (g *GitHub) start(ctx context.Context, branch string) (Head, error) {
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	in := map[string]string{"message": "Start MixYun's sync", "content": base64.StdEncoding.EncodeToString([]byte(readme)), "branch": branch}
	err := g.call(ctx, "PUT", g.repo("contents/"+ReadmeFile), in, &out)
	var ae *APIError
	if errors.As(err, &ae) && (ae.Status == http.StatusUnprocessableEntity || ae.Status == http.StatusConflict) {
		// Another computer started it meanwhile.
		return Head{}, ErrMoved
	}
	if err != nil {
		return Head{}, err
	}
	return g.commit(ctx, out.Commit.SHA)
}

// repo is the address of the repository's endpoint p.
func (g *GitHub) repo(p string) string {
	api := strings.TrimSuffix(g.API, "/")
	if api == "" {
		api = "https://api.github.com"
	}
	u := api + "/repos/" + url.PathEscape(g.Owner) + "/" + url.PathEscape(g.Name)
	if p != "" {
		u += "/" + p
	}
	return u
}

// call sends a request to GitHub's API, in as JSON, and reads the answer
// into out, unless it is nil.
func (g *GitHub) call(ctx context.Context, method, u string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+g.Token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := g.Client
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 200<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		var msg struct {
			Message string `json:"message"`
		}
		json.Unmarshal(data, &msg)
		switch res.StatusCode {
		case http.StatusUnauthorized:
			return ErrBadToken
		case http.StatusNotFound:
			return ErrNoRepo
		case http.StatusForbidden:
			if res.Header.Get("X-RateLimit-Remaining") != "0" && !strings.Contains(strings.ToLower(msg.Message), "rate limit") {
				return ErrForbidden
			}
		}
		return &APIError{Status: res.StatusCode, Message: msg.Message}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}
