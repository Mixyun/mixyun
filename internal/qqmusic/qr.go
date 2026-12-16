package qqmusic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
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

// QRCheck polls key once. When the user confirmed the sign-in, it returns
// QRSigned and the session of the cookies QQ answered with.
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
	cookies := map[string]string{}
	for _, cookie := range resp.Cookies() {
		if cookie.Name != "" && cookie.Value != "" {
			cookies[cookie.Name] = cookie.Value
		}
	}
	session := Session{Cookies: cookies}.normalize()
	if !session.SignedIn() {
		return 0, Session{}, errors.New("qqmusic: sign-in did not return a session")
	}
	return status, session, nil
}
