package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
)

var errNASRange = errors.New("NAS: expected a valid partial audio response")

func (account NASAccount) key() string {
	digest := sha256.Sum256([]byte(strings.TrimRight(account.Folder, "/") + "\x00" + account.Username))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func (account NASAccount) Track(directory, name string) media.Track {
	encoded := base64.RawURLEncoding.EncodeToString([]byte(path.Join(directory, name)))
	return media.Track{ID: media.ID(media.SourceNAS, account.key()+"."+encoded), Source: media.SourceNAS, Title: strings.TrimSuffix(name, path.Ext(name))}
}

type nasFileRequest struct {
	*http.Request
	fingerprint string
}

func (application *App) nasFile(id string) (*nasFileRequest, string, error) {
	if !application.mediaOn(media.SourceNAS) {
		return nil, "", errSourceUnavailable
	}
	login, err := application.nasStore.Load()
	if err != nil {
		return nil, "", ErrNASAccess
	}
	return nasRequestForFile(login, id)
}

func nasRequestForFile(login nasCredential, id string) (*nasFileRequest, string, error) {
	source, native, err := media.ParseID(id)
	if err != nil || source != media.SourceNAS {
		return nil, "", media.ErrBadID
	}
	key, encoded, ok := strings.Cut(native, ".")
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	filename := string(decoded)
	if !ok || err != nil || !localfiles.Plays(filename) {
		return nil, "", media.ErrBadID
	}
	if key != (NASAccount{login.Folder, login.Username}).key() {
		return nil, "", ErrNASAccess
	}
	file, err := nasURL(login, filename)
	if err != nil {
		return nil, "", err
	}
	file.Path = strings.TrimSuffix(file.Path, "/")
	request, err := http.NewRequest(http.MethodGet, file.String(), nil)
	if err != nil {
		return nil, "", ErrNASAddress
	}
	request.SetBasicAuth(login.Username, login.Password)
	request.Header.Set("Accept-Encoding", "identity")
	return &nasFileRequest{request, login.Fingerprint}, native, nil
}

type nasAudio struct {
	*stream.Ranges
	session     context.Context
	detach      func() bool
	stop        context.CancelFunc
	client      *http.Client
	request     *http.Request
	interrupted func() bool
	mu          sync.Mutex
	cancel      context.CancelFunc
	etag        string
}

func (application *App) openNAS(ctx context.Context, native string, interrupted func() bool) (audio.Source, error) {
	application.nasMu.Lock()
	request, _, err := application.nasFile(media.ID(media.SourceNAS, native))
	if application.nasSession == nil {
		application.nasSession, application.nasStop = context.WithCancel(context.Background())
	}
	session := application.nasSession
	application.nasMu.Unlock()
	if err != nil {
		return nil, err
	}
	return application.openNASRequest(ctx, session, request, interrupted)
}

func (application *App) openNASRequest(ctx, session context.Context, request *nasFileRequest, interrupted func() bool) (audio.Source, error) {
	if session.Err() != nil {
		return nil, context.Canceled
	}
	ctx, stop := context.WithCancel(ctx)
	reader := &nasAudio{client: nasClient(application.nasTransport, request.URL, request.fingerprint), request: request.Request, session: session, stop: stop, detach: context.AfterFunc(session, stop)}
	ranges, err := stream.OpenRangeReader(ctx, reader.readBlock)
	if err != nil {
		reader.detach()
		stop()
		return nil, err
	}
	reader.Ranges = ranges
	reader.interrupted = interrupted
	return reader, nil
}

func (reader *nasAudio) Close() error {
	reader.detach()
	reader.stop()
	return reader.Ranges.Close()
}

func (reader *nasAudio) Read(buffer []byte) (int, error) {
	if reader.session.Err() != nil {
		return 0, ErrNASAccess
	}
	return reader.Ranges.Read(buffer)
}

func (reader *nasAudio) Wake() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.cancel != nil && reader.interrupted != nil && reader.interrupted() {
		reader.cancel()
	}
}

func (reader *nasAudio) readBlock(parent context.Context, offset, length int64) ([]byte, int64, error) {
	ctx, cancel := context.WithCancel(parent)
	reader.mu.Lock()
	reader.cancel = cancel
	reader.mu.Unlock()
	defer cancel()
	if reader.interrupted != nil && reader.interrupted() {
		return nil, 0, stream.ErrInterrupted
	}
	request := reader.request.Clone(ctx)
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
	if reader.etag != "" {
		request.Header.Set("If-Match", reader.etag)
	}
	for attempt := 0; attempt < 2; attempt++ {
		data, size, err := reader.fetch(request, offset, length)
		if ctx.Err() != nil {
			if parent.Err() != nil {
				return nil, 0, parent.Err()
			}
			return nil, 0, stream.ErrInterrupted
		}
		if !errors.Is(err, ErrNASListing) {
			return data, size, err
		}
	}
	return nil, 0, ErrNASListing
}

func (reader *nasAudio) fetch(request *http.Request, offset, length int64) ([]byte, int64, error) {
	response, err := reader.client.Do(request)
	if err != nil {
		return nil, 0, ErrNASListing
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == 401 || response.StatusCode == 403:
		return nil, 0, ErrNASAccess
	case response.StatusCode >= 500:
		return nil, 0, ErrNASListing
	case response.StatusCode != http.StatusPartialContent:
		return nil, 0, errNASRange
	}
	var start, end, size int64
	header := response.Header.Get("Content-Range")
	_, err = fmt.Sscanf(header, "bytes %d-%d/%d", &start, &end, &size)
	if err != nil || start != offset || end < start || end >= size || end-start >= length || header != fmt.Sprintf("bytes %d-%d/%d", start, end, size) {
		return nil, 0, errNASRange
	}
	tag := response.Header.Get("ETag")
	if reader.etag != "" && tag != "" && tag != reader.etag {
		return nil, 0, errNASRange
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, end-start+2))
	if err != nil || int64(len(data)) != end-start+1 {
		return nil, 0, ErrNASListing
	}
	if strings.HasPrefix(tag, `"`) {
		reader.etag = tag
	}
	return data, size, nil
}
