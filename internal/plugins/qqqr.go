package plugins

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/eclipse/paho.golang/packets"
	"github.com/grafana/sobek"
	"golang.org/x/net/websocket"
)

// QQ Music delivers app scan events over MQTT 5. Keep the broker, path and
// subscription fixed; plugins do not get arbitrary socket access.
var qrID = regexp.MustCompile(`^[a-zA-Z0-9_=:.-]{1,256}$`)
var errQR = errors.New("QQ 音乐扫码连接失败，请刷新二维码")

type qrStream struct {
	id     string
	cancel context.CancelFunc
	events chan map[string]string
}

func (pl *plugin) qqMusicQR(call sobek.FunctionCall) sobek.Value {
	pl.requirePermission("network")
	op, id := call.Argument(0).String(), call.Argument(1).String()
	s := pl.qqStream
	if op == "close" || op == "start" {
		if s != nil {
			s.cancel()
			pl.qqStream = nil
		}
		if op == "close" {
			return sobek.Undefined()
		}
		if !qrID.MatchString(id) {
			panic(pl.vm.NewTypeError("invalid QR ID"))
		}
		lifetime, cancel := context.WithTimeout(pl.ctx, 15*time.Minute)
		s = &qrStream{id, cancel, make(chan map[string]string, 4)}
		pl.qqStream = s
		return pl.network(func(ctx context.Context) (any, error) {
			dial, stop := context.WithTimeout(ctx, 12*time.Second)
			defer stop()
			detach := context.AfterFunc(lifetime, stop)
			defer detach()
			ws, err := connectQR(dial, id)
			if err != nil {
				cancel()
				close(s.events)
				return nil, errQR
			}
			pl.work.Add(1)
			go func() {
				defer pl.work.Done()
				defer cancel()
				defer close(s.events)
				s.listen(lifetime, ws)
			}()
			return true, nil
		})
	}
	if op != "poll" || s == nil || s.id != id {
		return sobek.Null()
	}
	select {
	case event, ok := <-s.events:
		if !ok {
			return sobek.Null()
		}
		return pl.fromGo(event)
	default:
		return sobek.Undefined()
	}
}

func sendQR(ws *websocket.Conn, p io.WriterTo) error {
	var b bytes.Buffer
	if _, err := p.WriteTo(&b); err != nil {
		return err
	}
	_, err := ws.Write(b.Bytes())
	return err
}

func readQR(ws *websocket.Conn) (any, error) {
	var frame []byte
	if err := websocket.Message.Receive(ws, &frame); err != nil {
		return nil, err
	}
	p, err := packets.ReadPacket(bytes.NewReader(frame))
	if err != nil {
		return nil, err
	}
	return p.Content, nil
}

func connectQR(ctx context.Context, id string) (*websocket.Conn, error) {
	const base = "wss://mu.y.qq.com/ws/handshake"
	addr := base
	for range 4 {
		cfg, err := websocket.NewConfig(addr, "https://y.qq.com")
		if err != nil {
			return nil, err
		}
		cfg.Protocol = []string{"mqtt"}
		cfg.Header.Set("Referer", "https://y.qq.com/")
		ws, err := cfg.DialContext(ctx)
		if err != nil {
			return nil, err
		}
		ws.PayloadType = websocket.BinaryFrame
		ws.MaxPayloadBytes = 65536
		stop := context.AfterFunc(ctx, func() { ws.Close() })
		deadline, _ := ctx.Deadline()
		ws.SetDeadline(deadline)
		next, err := subscribeQR(ws, id)
		if !stop() || err != nil {
			ws.Close()
			return nil, errQR
		}
		if next == "" {
			ws.SetDeadline(time.Time{})
			return ws, nil
		}
		ws.Close()
		if !qrID.MatchString(next) {
			return nil, errQR
		}
		addr = base + "/" + next
	}
	return nil, errQR
}

func subscribeQR(ws *websocket.Conn, id string) (string, error) {
	c := &packets.Connect{
		ProtocolName: "MQTT", ProtocolVersion: 5, CleanStart: true, KeepAlive: 45,
		ClientID: fmt.Sprint(time.Now().UnixNano() / 100),
		Properties: &packets.Properties{AuthMethod: "pass", User: []packets.User{
			{Key: "tmeAppID", Value: "qqmusic"},
			{Key: "business", Value: "management"},
			{Key: "hashTag", Value: id},
			{Key: "clientTag", Value: "management.user"},
			{Key: "userID", Value: id},
		}},
	}
	if err := sendQR(ws, c); err != nil {
		return "", err
	}
	msg, err := readQR(ws)
	ack, ok := msg.(*packets.Connack)
	if err != nil || !ok {
		return "", errQR
	}
	if ack.ReasonCode == 0x9d && ack.Properties.ServerReference != "" {
		return ack.Properties.ServerReference, nil
	}
	if ack.ReasonCode != 0 {
		return "", errQR
	}
	sub := &packets.Subscribe{
		PacketID:      1,
		Subscriptions: []packets.SubOptions{{Topic: "management.qrcode_login/" + id}},
		Properties: &packets.Properties{User: []packets.User{
			{Key: "authorization", Value: "tmelogin"},
			{Key: "pubsub", Value: "unicast"},
		}},
	}
	if err := sendQR(ws, sub); err != nil {
		return "", err
	}
	msg, err = readQR(ws)
	a, ok := msg.(*packets.Suback)
	if err != nil || !ok || a.PacketID != 1 || len(a.Reasons) != 1 || a.Reasons[0] > 2 {
		return "", errQR
	}
	return "", nil
}

func (s *qrStream) listen(ctx context.Context, ws *websocket.Conn) {
	defer ws.Close()
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()
	ping := time.NewTicker(18 * time.Second)
	defer ping.Stop()
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-ping.C:
				ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if _, err := ws.Write([]byte{0xc0, 0}); err != nil {
					ws.Close()
					return
				}
			}
		}
	}()
	for {
		ws.SetReadDeadline(time.Now().Add(50 * time.Second))
		msg, err := readQR(ws)
		if err != nil {
			return
		}
		if _, ok := msg.(*packets.Pingresp); ok {
			continue
		}
		p, ok := msg.(*packets.Publish)
		if !ok || p.Topic != "management.qrcode_login/"+s.id {
			return
		}
		for _, prop := range p.Properties.User {
			if prop.Key == "type" {
				select {
				case s.events <- map[string]string{"type": prop.Value, "payload": string(p.Payload)}:
				default:
					return
				}
				if prop.Value != "scanned" {
					return
				}
				break
			}
		}
	}
}
