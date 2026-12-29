//go:build linux && !android && (amd64 || arm64)

package output

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"unsafe"
)

func TestPipeWireActivity(t *testing.T) {
	g := pipeGraph{}
	check := func(want bool, s string) {
		t.Helper()
		var batch []pipeObject
		if err := json.Unmarshal([]byte(s), &batch); err != nil {
			t.Fatal(err)
		}
		if got := g.update(batch); got != want {
			t.Errorf("%s: got busy=%v", s, got)
		}
	}
	check(false, fmt.Sprintf(`[
 {"id":1,"type":"PipeWire:Interface:Client","info":{"props":{"application.process.id":%d}}},
 {"id":2,"type":"PipeWire:Interface:Node","info":{"state":"running","props":{"media.class":"Stream/Output/Audio","client.id":1}}},
 {"id":3,"type":"PipeWire:Interface:Node","info":{"state":"running","props":{"media.class":"Stream/Input/Audio"}}},
 {"id":4,"type":"PipeWire:Interface:Node","info":{"state":"running","props":{"media.class":"Audio/Sink"}}},
 {"id":5,"type":"PipeWire:Interface:Node","info":{"state":"idle","props":{"media.class":"Stream/Output/Audio"}}},
 {"id":6,"type":"PipeWire:Interface:Node","info":{"state":"running","props":{"media.class":"Stream/Output/Audio"},"params":{"Props":[{"mute":true}]}}},
 {"id":7,"type":"PipeWire:Interface:Node","info":{"state":"running","props":{"media.class":"Stream/Output/Audio"},"params":{"Props":[{"channelVolumes":[0,0]}]}}}
 ]`, os.Getpid()))
	check(true, `[{"id":5,"type":"PipeWire:Interface:Node","info":{"state":"running","props":{"media.class":"Stream/Output/Audio","application.process.id":"12345678"}}}]`)
	check(true, `[{"id":6,"type":"PipeWire:Interface:Node","info":{"state":"running","props":{"media.class":"Stream/Output/Audio"},"params":{"Props":[{"channelVolumes":[0,0.25]}]}}}]`)
	check(true, `[{"id":5,"info":null}]`)
	check(false, `[{"id":6,"info":null}]`)
}

func TestPulseInputLayout(t *testing.T) {
	var i paSinkInputInfo
	if unsafe.Offsetof(i.mute) != 336 || unsafe.Offsetof(i.props) != 344 || unsafe.Offsetof(i.corked) != 352 {
		t.Fatalf("pa_sink_input_info offsets: %d, %d, %d", unsafe.Offsetof(i.mute), unsafe.Offsetof(i.props), unsafe.Offsetof(i.corked))
	}
}
