package app

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
)

// NASAccount identifies the one saved music root. The password never leaves Accounts.
type NASAccount struct{ Folder, Username string }
type NASEntry struct {
	Name      string
	Directory bool
	Version   string
}

var (
	ErrNASAddress = errors.New("NAS: expected HTTPS or a private IP folder and credentials")
	ErrNASAccess  = errors.New("NAS: access denied")
	ErrNASListing = errors.New("NAS: cannot read WebDAV directory")
)

func (s *Accounts) NASAccount(ctx context.Context) (NASAccount, error) {
	if !s.a.mediaOn(media.SourceNAS) {
		return NASAccount{}, errSourceUnavailable
	}
	login, err := s.a.nasStore.Load()
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return NASAccount{}, nil
	}
	return NASAccount{login.Folder, login.Username}, err
}

func (s *Accounts) NASDisconnect() error {
	s.a.nasMu.Lock()
	defer s.a.nasMu.Unlock()
	if err := s.a.nasStore.Clear(); err != nil {
		return err
	}
	if s.a.nasStop != nil {
		s.a.nasStop()
	}
	return nil
}

func (s *Accounts) NASConnect(ctx context.Context, account NASAccount, password string) ([]NASEntry, error) {
	return s.NASConnectPinned(ctx, account, password, "")
}

func (s *Accounts) NASConnectPinned(ctx context.Context, account NASAccount, password, fingerprint string) ([]NASEntry, error) {
	login := nasCredential{Folder: strings.TrimSpace(account.Folder), Username: strings.TrimSpace(account.Username), Password: password, Fingerprint: fingerprint}
	entries, err := s.browseNAS(ctx, login, "", nil)
	if err != nil {
		return nil, err
	}
	s.a.nasMu.Lock()
	defer s.a.nasMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.a.nasStore.Save(login); err != nil {
		return nil, err
	}
	if s.a.nasStop != nil {
		s.a.nasStop()
	}
	s.a.nasSession, s.a.nasStop = context.WithCancel(context.Background())
	return entries, nil
}

func (s *Accounts) NASList(ctx context.Context, account NASAccount, directory string) ([]NASEntry, error) {
	login, err := s.a.nasStore.Load()
	if err != nil {
		return nil, err
	}
	if login.Folder != account.Folder || login.Username != account.Username {
		return nil, ErrNASAccess
	}
	return s.browseNAS(ctx, login, directory, nil)
}

// The plugin sees only kinds and extensions. Only entries from this
// response can be selected, preserving WebDAV path and origin checks.
func (s *Accounts) browseNAS(ctx context.Context, login nasCredential, directory string, cover *NASEntry) ([]NASEntry, error) {
	if !s.a.mediaOn(media.SourceNAS) {
		return nil, errSourceUnavailable
	}
	entries, err := listNASWithCover(ctx, s.a.nasTransport, login, directory, cover)
	if err != nil || !s.a.PluginSources().Managed() {
		return entries, err
	}
	type entryKind struct {
		Directory bool   `json:"directory"`
		Extension string `json:"extension"`
	}
	kinds := make([]entryKind, len(entries))
	for i, e := range entries {
		kinds[i] = entryKind{e.Directory, strings.TrimPrefix(path.Ext(e.Name), ".")}
	}
	var selected []int
	if err := s.a.PluginSources().CallProvider(ctx, media.NASSetting, "browse", kinds, &selected); err != nil {
		return nil, err
	}
	out := make([]NASEntry, 0, len(selected))
	seen := make([]bool, len(entries))
	for _, i := range selected {
		if i < 0 || i >= len(entries) || seen[i] {
			return nil, ErrNASListing
		}
		seen[i] = true
		out = append(out, entries[i])
	}
	return out, nil
}

func validNASPath(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00\r\n")
}

func nasURL(login nasCredential, directory string) (*url.URL, error) {
	root, err := url.Parse(login.Folder)
	if err != nil || !validNASOrigin(root, login.Fingerprint) || root.Hostname() == "" || root.User != nil || root.RawQuery != "" || root.ForceQuery || root.Fragment != "" || login.Username == "" || strings.Contains(login.Username, ":") || login.Password == "" {
		return nil, ErrNASAddress
	}
	if directory != "" {
		for part := range strings.SplitSeq(directory, "/") {
			if !validNASPath(part) {
				return nil, ErrNASAddress
			}
		}
	}
	root.Path = path.Join("/", root.Path, directory)
	if root.Path != "/" {
		root.Path += "/"
	}
	root.RawPath = ""
	return root, nil
}

func nasClient(transport http.RoundTripper, root *url.URL, fingerprint string) *http.Client {
	if privateNAS(root) {
		direct := nasDirectTransport(fingerprint)
		if test, ok := transport.(*http.Transport); ok {
			direct.DialContext = test.DialContext
		}
		transport = direct
	}
	return &http.Client{Timeout: 30 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func listNAS(ctx context.Context, transport http.RoundTripper, login nasCredential, directory string) ([]NASEntry, error) {
	return listNASWithCover(ctx, transport, login, directory, nil)
}

func listNASWithCover(ctx context.Context, transport http.RoundTripper, login nasCredential, directory string, cover *NASEntry) ([]NASEntry, error) {
	root, err := nasURL(login, directory)
	if err != nil {
		return nil, err
	}
	const body = `<propfind xmlns="DAV:"><prop><resourcetype/><getetag/><getlastmodified/><getcontentlength/></prop></propfind>`
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", root.String(), strings.NewReader(body))
	if err != nil {
		return nil, ErrNASAddress
	}
	req.SetBasicAuth(login.Username, login.Password)
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	client := nasClient(transport, root, login.Fingerprint)
	if privateNAS(root) {
		defer client.CloseIdleConnections()
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var verification *tls.CertificateVerificationError
		if privateNAS(root) && login.Fingerprint == "" && errors.As(err, &verification) && len(verification.UnverifiedCertificates) > 0 {
			return nil, &NASCertificateError{Fingerprint: nasFingerprint(verification.UnverifiedCertificates[0])}
		}
		return nil, ErrNASListing
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrNASAccess
	case http.StatusMultiStatus:
		entries, err := parseNAS(root, resp.Body, cover)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return entries, err
	default:
		return nil, ErrNASListing
	}
}

type nasResponse struct {
	Href  string `xml:"DAV: href"`
	Props []struct {
		Status   string `xml:"DAV: status"`
		ETag     string `xml:"DAV: prop>getetag"`
		Modified string `xml:"DAV: prop>getlastmodified"`
		Length   string `xml:"DAV: prop>getcontentlength"`
		Type     *struct {
			Collection *struct{} `xml:"DAV: collection"`
		} `xml:"DAV: prop>resourcetype"`
	} `xml:"DAV: propstat"`
}

// Read one response at a time. Only retain direct children of the requested
// directory, and build future requests from their names, never server URLs.
func parseNAS(root *url.URL, reader io.Reader, cover *NASEntry) ([]NASEntry, error) {
	const limit = 32 << 20
	bounded := &io.LimitedReader{R: reader, N: limit + 1}
	decoder := xml.NewDecoder(bounded)
	entries := make([]NASEntry, 0)
	seen := make(map[string]bool)
	var started, finished, self bool
	for {
		token, err := decoder.Token()
		if err == io.EOF && finished && self && bounded.N > 0 {
			break
		}
		if err != nil || bounded.N == 0 {
			return nil, ErrNASListing
		}
		switch el := token.(type) {
		case xml.StartElement:
			if !started {
				if el.Name != (xml.Name{Space: "DAV:", Local: "multistatus"}) {
					return nil, ErrNASListing
				}
				started = true
				continue
			}
			if finished {
				return nil, ErrNASListing
			}
			if el.Name != (xml.Name{Space: "DAV:", Local: "response"}) {
				if decoder.Skip() != nil {
					return nil, ErrNASListing
				}
				continue
			}
			var item nasResponse
			if decoder.DecodeElement(&item, &el) != nil {
				return nil, ErrNASListing
			}
			href, err := root.Parse(strings.TrimSpace(item.Href))
			if err != nil || item.Href == "" || href.User != nil || href.Scheme != root.Scheme || !strings.EqualFold(href.Host, root.Host) || href.RawQuery != "" || href.Fragment != "" || strings.Contains(strings.ToLower(href.EscapedPath()), "%2f") {
				continue
			}
			readable := false
			for _, prop := range item.Props {
				fields := strings.Fields(prop.Status)
				if len(fields) < 2 || fields[1] != "200" || prop.Type == nil {
					continue
				}
				readable = true
				folder := prop.Type.Collection != nil
				if strings.TrimSuffix(href.Path, "/") == strings.TrimSuffix(root.Path, "/") {
					self = folder
					break
				}
				name, child := strings.CutPrefix(strings.TrimSuffix(href.Path, "/"), root.Path)
				if child && validNASPath(name) && !seen[name] {
					seen[name] = true
					version := prop.ETag
					if version == "" && prop.Modified != "" && prop.Length != "" {
						version = prop.Modified + "/" + prop.Length
					}
					entry := NASEntry{Name: name, Directory: folder, Version: version}
					if folder || localfiles.Plays(name) {
						entries = append(entries, entry)
					} else if cover != nil {
						rank := localfiles.CoverPriority(name)
						if rank > 0 && (cover.Name == "" || rank < localfiles.CoverPriority(cover.Name)) {
							*cover = entry
						}
					}
				}
				break
			}
			if !readable && strings.HasPrefix(href.Path, root.Path) {
				return nil, ErrNASListing
			}
		case xml.EndElement:
			finished = true
		}
	}
	slices.SortFunc(entries, func(a, b NASEntry) int {
		if a.Directory != b.Directory {
			if a.Directory {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return entries, nil
}
