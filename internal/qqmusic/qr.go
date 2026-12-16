package qqmusic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The QR login endpoints of QQ Connect, which QQ Music's web sign-in uses.
const (
	qrBase    = "https://ssl.ptlogin2.qq.com"
	qrAppID   = "716027609"
	qr3rdAID  = "100497308"
	qrJumpURL = "https://graph.qq.com/oauth2.0/login_jump"
)

// QRStatus is the state of a QQ Music QR login challenge. The numbers are
// the codes of QQ's ptuiCB answer.
type QRStatus int

const (
	QRExpired QRStatus = 65
	QRWaiting QRStatus = 66
	QRConfirm QRStatus = 67
	QRSigned  QRStatus = 0
)

// QRChallenge is a QQ Music QR login challenge: the key that ties the polls
// to the QR code, the image to show, and the address it came from.
type QRChallenge struct {
	Key   string
	URL   string
	Image []byte
}

func (c *Client) qrBaseURL() string {
	if c.QRBaseURL != "" {
		return strings.TrimRight(c.QRBaseURL, "/")
	}
	return qrBase
}

// QRKey asks QQ Music for a new QR login challenge: the QR image and the
// qrsig cookie that QRCheck polls with.
func (c *Client) QRKey(ctx context.Context) (QRChallenge, error) {
	u := c.qrBaseURL() + "/ptqrshow?" + url.Values{
		"appid": {qrAppID}, "e": {"2"}, "l": {"M"}, "s": {"3"},
		"d": {"72"}, "v": {"4"}, "t": {strconv.FormatInt(time.Now().UnixNano(), 10)},
		"daid": {"383"}, "pt_3rd_aid": {qr3rdAID},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return QRChallenge{}, fmt.Errorf("qqmusic: building the QR request: %w", err)
	}
	req.Header.Set("User-Agent", "Mixyun/0.9.1")
	resp, err := c.http().Do(req)
	if err != nil {
		return QRChallenge{}, fmt.Errorf("qqmusic: asking for a QR code: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return QRChallenge{}, fmt.Errorf("qqmusic: QR code answered HTTP %d", resp.StatusCode)
	}
	image, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return QRChallenge{}, fmt.Errorf("qqmusic: reading the QR code: %w", err)
	}
	var key string
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "qrsig" && cookie.Value != "" {
			key = cookie.Value
			break
		}
	}
	if key == "" {
		return QRChallenge{}, errors.New("qqmusic: QR code without a qrsig cookie")
	}
	return QRChallenge{Key: key, URL: u, Image: image}, nil
}

// qrToken computes ptqrtoken from the qrsig cookie, as QQ Connect expects.
func qrToken(qrsig string) string {
	var e uint32
	for i := 0; i < len(qrsig); i++ {
		e += (e << 5) + uint32(qrsig[i])
	}
	return strconv.FormatUint(uint64(e&0x7fffffff), 10)
}

var qrAnswer = regexp.MustCompile(`ptuiCB\('(\d+)','\d+','([^']*)','\d+','([^']*)','([^']*)'\)`)

// maxLoginHops bounds how many redirects the authorization exchange may
// follow.
const maxLoginHops = 10

// QRCheck polls key once. When the user confirmed the sign-in, it completes
// the authorization exchange at the address QQ answered with, verifies the
// resulting QQ Music session against the gateway, and returns it with the
// membership the gateway reported. A session without the music key, or one
// the gateway refuses, is an error and no session.
func (c *Client) QRCheck(ctx context.Context, key string) (QRStatus, Session, error) {
	if strings.TrimSpace(key) == "" {
		return 0, Session{}, errors.New("qqmusic: empty QR key")
	}
	u := c.qrBaseURL() + "/ptqrlogin?" + url.Values{
		"u1":         {qrJumpURL},
		"ptqrtoken":  {qrToken(key)},
		"ptredirect": {"0"},
		"h":          {"1"},
		"t":          {"1"},
		"g":          {"1"},
		"from_u1":    {"2"},
		"pt_3rd_aid": {qr3rdAID},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, Session{}, fmt.Errorf("qqmusic: building the QR check: %w", err)
	}
	req.Header.Set("User-Agent", "Mixyun/0.9.1")
	req.Header.Set("Cookie", "qrsig="+key)
	resp, err := c.http().Do(req)
	if err != nil {
		return 0, Session{}, fmt.Errorf("qqmusic: checking the QR code: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, Session{}, fmt.Errorf("qqmusic: QR check answered HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, Session{}, fmt.Errorf("qqmusic: reading the QR check: %w", err)
	}
	m := qrAnswer.FindSubmatch(raw)
	if len(m) != 5 {
		return 0, Session{}, errors.New("qqmusic: malformed QR check answer")
	}
	code, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0, Session{}, fmt.Errorf("qqmusic: QR check code: %w", err)
	}
	status := QRStatus(code)
	if status != QRSigned {
		return status, Session{}, nil
	}
	cookies := cookiesOf(resp.Cookies())
	jump := strings.TrimSpace(string(m[2]))
	if jump == "" {
		return 0, Session{}, errors.New("qqmusic: sign-in answered without an authorization address")
	}
	exchanged, err := c.followLogin(ctx, jump, cookies)
	if err != nil {
		return 0, Session{}, err
	}
	for name, value := range exchanged {
		cookies[name] = value
	}
	session := Session{Cookies: cookies}.normalize()
	if !session.SignedIn() {
		return 0, Session{}, errors.New("qqmusic: sign-in did not return a music key")
	}
	session, err = c.VerifySession(ctx, session)
	if err != nil {
		return 0, Session{}, err
	}
	return status, session, nil
}

// followLogin completes the authorization exchange: it opens the address
// QQ's QR check answered with, follows its redirects, and returns the
// cookies each answer sets. cookies is what the QR check already holds.
func (c *Client) followLogin(ctx context.Context, rawURL string, cookies map[string]string) (map[string]string, error) {
	collected := map[string]string{}
	current := rawURL
	for hop := 0; hop < maxLoginHops; hop++ {
		u, err := url.Parse(current)
		if err != nil {
			return nil, fmt.Errorf("qqmusic: bad authorization address: %w", err)
		}
		if err := c.checkLoginURL(u); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("qqmusic: building the authorization request: %w", err)
		}
		req.Header.Set("User-Agent", "Mixyun/0.9.1")
		req.Header.Set("Cookie", cookieHeaderOf(cookies))
		client := *c.http()
		// Follow redirects by hand, so every hop's cookies are kept.
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("qqmusic: completing the sign-in: %w", err)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		for name, value := range cookiesOf(resp.Cookies()) {
			cookies[name] = value
			collected[name] = value
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			location := resp.Header.Get("Location")
			if location == "" {
				return nil, errors.New("qqmusic: authorization redirected without an address")
			}
			next, err := u.Parse(location)
			if err != nil {
				return nil, fmt.Errorf("qqmusic: bad authorization redirect: %w", err)
			}
			current = next.String()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("qqmusic: authorization answered HTTP %d", resp.StatusCode)
		}
		return collected, nil
	}
	return nil, errors.New("qqmusic: too many redirects during sign-in")
}

// checkLoginURL refuses an authorization address the exchange may not open:
// one with another scheme, a user or a port, or, outside tests, one that is
// not QQ's.
func (c *Client) checkLoginURL(u *url.URL) error {
	if u.User != nil {
		return fmt.Errorf("qqmusic: refusing authorization address %q", u.Redacted())
	}
	if c.QRBaseURL != "" {
		// Tests point the QR endpoints at their own server.
		if u.Scheme != "https" && u.Scheme != "http" {
			return fmt.Errorf("qqmusic: refusing authorization address %q", u.Redacted())
		}
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if u.Port() != "" || u.Scheme != "https" || (host != "qq.com" && !strings.HasSuffix(host, ".qq.com")) {
		return fmt.Errorf("qqmusic: refusing authorization address %q", u.Redacted())
	}
	return nil
}

func cookiesOf(cookies []*http.Cookie) map[string]string {
	out := make(map[string]string, len(cookies))
	for _, cookie := range cookies {
		if cookie.Name != "" && cookie.Value != "" {
			out[cookie.Name] = cookie.Value
		}
	}
	return out
}

// cookieHeaderOf writes cookies as a Cookie header, sorted by name.
func cookieHeaderOf(cookies map[string]string) string {
	names := make([]string, 0, len(cookies))
	for name := range cookies {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+cookies[name])
	}
	return strings.Join(parts, "; ")
}
