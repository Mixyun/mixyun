package pluginsources

// Streaming audio resolved by a plugin source. The address the plugin gave
// never reaches the engine directly: the main program keeps it in memory
// under an opaque handle, opens it over a validated, range-capable https
// connection on declared public hosts, and checks the first bytes are audio
// before the engine can play them.

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/stream"
)

const (
	pluginAudioBlockLimit = 256 << 10
	pluginAudioMaxSize    = 1 << 30
	pluginUserAgent       = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
		"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"
)

// TokenValid reports whether token is the opaque handle shape given to a
// prepared plugin source's audio.
func TokenValid(token string) bool {
	if len(token) != 32 {
		return false
	}
	for _, r := range token {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return !strings.ContainsAny(token, "/?#")
}

// DefaultAudioClient builds the HTTP client for a plugin source's audio,
// refusing private/local hosts and unapproved redirects. Declared HTTPS
// hosts may resolve to a TUN proxy's Fake-IP in the benchmarking range.
func DefaultAudioClient(hosts []string) *http.Client {
	base, _ := http.DefaultTransport.(*http.Transport)
	var tr *http.Transport
	if base != nil {
		tr = base.Clone()
	} else {
		tr = &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	}
	tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		host = strings.ToLower(host)
		dialer := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		dialer.Control = func(_, resolved string, _ syscall.RawConn) error {
			return checkAudioDialAddress(host, port, resolved, hosts)
		}
		return dialer.DialContext(ctx, network, address)
	}
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return errors.New("plugin audio: too many redirects")
			}
			if _, err := ValidateAudioURL(req.URL.String(), hosts); err != nil {
				return &audioAddressError{reason: "refusing a redirect: " + err.Error()}
			}
			return nil
		},
	}
}

type audioAddressError struct {
	reason string
}

func (e *audioAddressError) Error() string { return "plugin audio: " + e.reason }

func checkAudioDialAddress(host, port, resolved string, hosts []string) error {
	resolvedHost, _, err := net.SplitHostPort(resolved)
	if err != nil {
		return &audioAddressError{reason: "refusing an invalid resolved address"}
	}
	ip := net.ParseIP(resolvedHost)
	if ip == nil {
		return &audioAddressError{reason: "refusing an invalid resolved IP address"}
	}
	if privateIP(ip) {
		return &audioAddressError{reason: fmt.Sprintf("refusing local or private IP address %s", ip)}
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
		// The TLS transport still authenticates the original domain.
		if port != "443" || !validPublicHostname(host) || !hostAllowed(host, hosts) {
			return &audioAddressError{reason: fmt.Sprintf("refusing Fake-IP %s outside a declared host's HTTPS connection", ip)}
		}
	}
	return nil
}

func privateIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		switch {
		case v4[0] == 0, v4[0] == 127, v4[0] >= 224:
			return true
		case v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127: // carrier-grade NAT
			return true
		}
	}
	return false
}

// OpenAudio opens the prepared audio of a plugin source for the engine,
// with range requests so it can seek. The handle is rechecked against reg,
// so disabling the plugin mid-queue stops it. If clientFn is nil,
// DefaultAudioClient is used.
func OpenAudio(ctx context.Context, reg *Registry, token string, interrupted func() bool, clientFn func(hosts []string) *http.Client) (audio.Source, error) {
	if reg == nil || !TokenValid(token) {
		return nil, errors.New("plugin audio: bad handle")
	}
	held, ok := reg.Held(token)
	if !ok {
		return nil, ErrDisabled
	}
	entry, ok := reg.Get(held.Source)
	if !ok {
		return nil, ErrDisabled
	}
	hosts := entry.Hosts
	rawURL, err := ValidateAudioURL(held.Audio.URL, hosts)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadAudio, err)
	}
	headers, err := validateAudioHeaders(held.Audio.Headers)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadAudio, err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, ErrBadAudio
	}
	req, err := http.NewRequest(http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, ErrBadAudio
	}
	req.Header.Set("User-Agent", pluginUserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Encoding", "identity")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if clientFn == nil {
		clientFn = DefaultAudioClient
	}
	reader := &pluginAudio{
		client:      clientFn(hosts),
		request:     req,
		mimeType:    held.Audio.MimeType,
		interrupted: interrupted,
	}
	ranges, err := stream.OpenRangeReader(ctx, reader.bufferedBlock)
	if err != nil {
		reader.closeBlock()
		return nil, pluginAudioError(err)
	}
	reader.Ranges = ranges
	return reader, nil
}

type pluginAudio struct {
	*stream.Ranges
	next        *audioPrefetch
	stall       time.Duration
	client      *http.Client
	request     *http.Request
	mimeType    string
	interrupted func() bool

	mu     sync.Mutex
	cancel context.CancelFunc
	closed bool
}

func (r *pluginAudio) Close() error {
	r.mu.Lock()
	r.closed = true
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if r.Ranges != nil {
		return r.Ranges.Close()
	}
	return nil
}

func (r *pluginAudio) closeBlock() {
	r.mu.Lock()
	r.closed = true
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (r *pluginAudio) Wake() {
	r.mu.Lock()
	cancel, interrupted := r.cancel, r.interrupted
	r.mu.Unlock()
	if cancel != nil && interrupted != nil && interrupted() {
		cancel()
	}
}

// A decoder can have barely a second of PCM queued. Fetch one validated
// range while it consumes the current one, keeping requests serial.
// Only the decoder owns next. Wake and Close interrupt readBlock as usual.
type audioPrefetch struct {
	offset int64
	cancel context.CancelFunc
	done   chan struct{}
	data   []byte
	size   int64
	err    error
}

func (r *pluginAudio) bufferedBlock(ctx context.Context, offset, length int64) ([]byte, int64, error) {
	length = min(length, pluginAudioBlockLimit)
	var data []byte
	var size int64
	if p := r.next; p != nil {
		r.next = nil
		if p.offset != offset {
			p.cancel()
		}
		// Join before starting another request: Wake has a single cancel slot.
		<-p.done
		p.cancel()
		if p.offset == offset && p.err == nil && int64(len(p.data)) <= length {
			data, size = p.data, p.size
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if r.interrupted != nil && r.interrupted() {
		return nil, 0, stream.ErrInterrupted
	}
	if data == nil {
		// A seek may have interrupted the speculative request. Retry on demand.
		var err error
		data, size, err = r.readBlock(ctx, offset, length)
		if err != nil {
			return nil, 0, err
		}
	}
	if end := offset + int64(len(data)); end < size {
		child, cancel := context.WithCancel(ctx)
		p := &audioPrefetch{offset: end, cancel: cancel, done: make(chan struct{})}
		r.next = p
		go func() {
			defer close(p.done)
			defer cancel()
			p.data, p.size, p.err = r.readBlock(child, end, min(2*length, pluginAudioBlockLimit, size-end))
		}()
	}
	return data, size, nil
}

func (r *pluginAudio) readBlock(parent context.Context, offset, length int64) ([]byte, int64, error) {
	ctx, cancel := context.WithCancel(parent)
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		cancel()
		return nil, 0, errors.New("plugin audio: closed")
	}
	r.cancel = cancel
	r.mu.Unlock()
	defer cancel()
	if r.interrupted != nil && r.interrupted() {
		return nil, 0, stream.ErrInterrupted
	}
	length = min(length, pluginAudioBlockLimit)
	req := r.request.Clone(ctx)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
	data, size, err := r.fetch(req, offset, length)
	if ctx.Err() != nil {
		if parent.Err() != nil {
			return nil, 0, parent.Err()
		}
		return nil, 0, stream.ErrInterrupted
	}
	return data, size, err
}

var errPluginStall = errors.New("plugin audio: timed out waiting for audio data")

// Bound time without progress, not the total transfer time of a large block.
type progressReader struct {
	io.Reader
	timer *time.Timer
	stall time.Duration
}

func (r progressReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if n > 0 {
		r.timer.Reset(r.stall)
	}
	return n, err
}

func (r *pluginAudio) fetch(req *http.Request, offset, length int64) ([]byte, int64, error) {
	stall := r.stall
	if stall <= 0 {
		stall = 12 * time.Second
	}
	ctx, cancel := context.WithCancelCause(req.Context())
	defer cancel(nil)
	timer := time.AfterFunc(stall, func() { cancel(errPluginStall) })
	defer timer.Stop()
	req = req.Clone(ctx)
	res, err := r.client.Do(req)
	if err != nil {
		if context.Cause(ctx) == errPluginStall {
			return nil, 0, errPluginStall
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, 0, err
		}
		var addressErr *audioAddressError
		if errors.As(err, &addressErr) {
			// The outer URL error can contain signed query parameters.
			return nil, 0, addressErr
		}
		return nil, 0, errors.New("plugin audio: the network failed")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK:
		return nil, 0, errors.New("plugin audio: the server did not answer a range request")
	default:
		return nil, 0, fmt.Errorf("plugin audio: the server answered HTTP %d", res.StatusCode)
	}
	var mp4Container bool
	if kind := strings.TrimSpace(res.Header.Get("Content-Type")); kind != "" {
		base, _, err := mime.ParseMediaType(kind)
		if err != nil {
			return nil, 0, errors.New("plugin audio: the response has no valid content type")
		}
		base = strings.ToLower(base)
		// Some DASH CDNs label the separate audio representation video/mp4.
		// Require an MP4 declaration, an MP4 header and normal audio decoding.
		mp4Container = base == "video/mp4" && r.mimeType == "audio/mp4"
		if !mp4Container && base != "application/octet-stream" && !strings.HasPrefix(base, "audio/") {
			return nil, 0, fmt.Errorf("plugin audio: the server answered %q, not audio", base)
		}
	}
	start, end, size, ok := parsePluginRange(res.Header.Get("Content-Range"))
	if !ok || start != offset || end < start || end >= size || end-start+1 > length || size > pluginAudioMaxSize {
		return nil, 0, errors.New("plugin audio: the server gave an unusable Content-Range")
	}
	timer.Reset(stall)
	data, err := io.ReadAll(io.LimitReader(progressReader{res.Body, timer, stall}, end-start+2))
	if context.Cause(ctx) == errPluginStall {
		return nil, 0, errPluginStall
	}
	if err != nil || int64(len(data)) != end-start+1 {
		return nil, 0, errors.New("plugin audio: the audio was cut short")
	}
	if offset == 0 {
		if mp4Container && !hasMP4Header(data) {
			return nil, 0, errors.New("plugin audio: the response is not an MP4 container")
		}
		if !looksLikeAudio(data) {
			return nil, 0, errors.New("plugin audio: the server did not answer with playable audio")
		}
	}
	return data, size, nil
}

func parsePluginRange(value string) (start, end, size int64, ok bool) {
	value = strings.TrimSpace(value)
	rest, found := strings.CutPrefix(value, "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	span, total, found := strings.Cut(rest, "/")
	if !found || total == "*" {
		return 0, 0, 0, false
	}
	a, b, found := strings.Cut(span, "-")
	if !found {
		return 0, 0, 0, false
	}
	start, err1 := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
	end, err2 := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
	size, err3 := strconv.ParseInt(strings.TrimSpace(total), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || start < 0 || end < start || size <= 0 {
		return 0, 0, 0, false
	}
	return start, end, size, true
}

func hasMP4Header(data []byte) bool {
	return len(data) >= 12 && string(data[4:8]) == "ftyp"
}

func looksLikeAudio(data []byte) bool {
	if len(data) >= 3 && string(data[:3]) == "ID3" {
		return true
	}
	if len(data) >= 4 {
		switch string(data[:4]) {
		case "fLaC", "OggS":
			return true
		}
		if data[0] == 0x1a && data[1] == 0x45 && data[2] == 0xdf && data[3] == 0xa3 {
			return true
		}
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		return true
	}
	if hasMP4Header(data) {
		return true
	}
	limit := min(len(data)-1, 4096)
	for i := 0; i < limit; i++ {
		if data[i] == 0xff && data[i+1]&0xe0 == 0xe0 {
			return true
		}
	}
	return false
}

func pluginAudioError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, stream.ErrInterrupted) || errors.Is(err, context.Canceled) {
		return stream.ErrInterrupted
	}
	return err
}
