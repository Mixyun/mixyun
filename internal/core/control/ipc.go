package control

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/player"

	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/store"
)

const endpointFile = "cli-instance.json"
const timeout = 25 * time.Second

type endpoint struct {
	Address, Token string
	LocalTLS       bool
}
type message struct {
	Token   string
	Request Request
}

// Listen is called only by the owner of the data lock. WriteFile publishes the
// random per-instance token atomically using a private temporary file.
func Listen(dir, kind string, svc Service) (func(), error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ep := endpoint{Address: ln.Addr().String(), Token: rand.Text(), LocalTLS: true}
	file := filepath.Join(dir, endpointFile)
	data, err := json.Marshal(ep)
	if err == nil {
		err = store.WriteFile(file, data)
	}
	if err != nil {
		ln.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	watchers := make(chan struct{}, 4) // Reserve capacity for ordinary commands.
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				wg.Go(func() {
					defer func() { <-slots }()
					serve(ctx, conn, ep.Token, kind, svc, watchers)
				})
			default:
				conn.Close()
			}
		}
	})
	return sync.OnceFunc(func() {
		os.Remove(file)
		cancel()
		ln.Close()
		wg.Wait()
	}), nil
}

func serve(ctx context.Context, conn net.Conn, token, kind string, svc Service, watchers chan struct{}) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	var msg message
	decoder := json.NewDecoder(io.LimitReader(conn, 65536))
	if decoder.Decode(&msg) != nil || subtle.ConstantTimeCompare([]byte(msg.Token), []byte(token)) != 1 {
		return
	}
	request, done := context.WithCancel(ctx)
	defer done()
	// Cancel an in-flight lookup if the caller exits before receiving its reply.
	go func() {
		var extra [1]byte
		_, _ = conn.Read(extra[:])
		done()
	}()
	if msg.Request == (Request{Command: "watch"}) && svc.Player != nil {
		select {
		case watchers <- struct{}{}:
			defer func() { <-watchers }()
			conn.SetDeadline(time.Time{})
			streamStatus(request, conn, kind, svc.Player)
		default:
			_ = json.NewEncoder(conn).Encode(Response{Instance: kind, Error: "too many watchers"})
		}
		return
	}
	conn.SetDeadline(time.Now().Add(timeout))
	bounded, cancel := context.WithTimeout(request, timeout-time.Second)
	defer cancel()
	if msg.Request == (Request{Command: "watch"}) {
		msg.Request.Command = "status"
	}
	out, err := svc.execute(bounded, msg.Request)
	out.Instance = kind
	out.OK = err == nil
	if err != nil {
		out.Error = err.Error()
	}
	_ = json.NewEncoder(conn).Encode(out)
}

func streamStatus(ctx context.Context, conn net.Conn, kind string, p *player.Player) {
	changed := make(chan struct{}, 1)
	unsubscribe := p.Subscribe(func(e player.Event) {
		if e == player.Progress {
			return
		}
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	defer unsubscribe()
	enc := json.NewEncoder(conn)
	event := "snapshot"
	for {
		conn.SetWriteDeadline(time.Now().Add(timeout))
		if enc.Encode(Response{OK: true, Instance: kind, Event: event, Status: statusOf(p.State()), Tracks: []Track{}}) != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
			event = "change"
		}
	}
}

func Call(ctx context.Context, dir string, request Request) (Response, error) {
	var out Response
	err := exchange(ctx, dir, request, func(_ net.Conn, dec *json.Decoder) error { return dec.Decode(&out) })
	return out, err
}

// Watch receives a snapshot followed by coalesced player changes until cancellation.
func Watch(ctx context.Context, dir string, emit func(Response) error) error {
	return exchange(ctx, dir, Request{Command: "watch"}, func(conn net.Conn, dec *json.Decoder) error {
		for {
			var out Response
			if err := dec.Decode(&out); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return err
			}
			if !out.OK {
				return errors.New(out.Error)
			}
			conn.SetReadDeadline(time.Time{})
			if err := emit(out); err != nil {
				return err
			}
		}
	})
}

func exchange(ctx context.Context, dir string, request Request, receive func(net.Conn, *json.Decoder) error) error {
	ep, err := readEndpoint(dir)
	if err != nil {
		return err
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp4", ep.Address)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(timeout))
	if err := json.NewEncoder(conn).Encode(message{ep.Token, request}); err != nil {
		return err
	}
	return receive(conn, json.NewDecoder(conn))
}

var errNoEndpoint = errors.New("no active CLI endpoint; start mixyun daemon, tui or desktop")

func readEndpoint(dir string) (endpoint, error) {
	data, err := os.ReadFile(filepath.Join(dir, endpointFile))
	if errors.Is(err, os.ErrNotExist) {
		return endpoint{}, errNoEndpoint
	}
	if err != nil {
		return endpoint{}, err
	}
	var ep endpoint
	if json.Unmarshal(data, &ep) != nil || ep.Token == "" {
		return endpoint{}, errors.New("invalid CLI endpoint")
	}
	host, _, err := net.SplitHostPort(ep.Address)
	if err != nil || host != "127.0.0.1" {
		return endpoint{}, errors.New("expected a local CLI endpoint")
	}
	return ep, nil
}

var ErrLegacyDesktop = errors.New("desktop uses the legacy local identity")

// LocalIdentity derives an ephemeral identity for the loopback-only TUI
// session. The desktop's long-lived LAN pairing key stays in its keychain.
func LocalIdentity(dir string) (*remote.Identity, error) {
	ep, err := readEndpoint(dir)
	if errors.Is(err, errNoEndpoint) || (err == nil && !ep.LocalTLS) {
		return nil, ErrLegacyDesktop
	}
	if err != nil {
		return nil, err
	}
	seed := sha256.Sum256([]byte("mixyun/local-tui/v1\x00" + ep.Token))
	return remote.IdentityOf(seed[:])
}
