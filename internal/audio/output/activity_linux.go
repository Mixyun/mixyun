//go:build linux && !android && (amd64 || arm64)

package output

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

// Prefer a single event stream, including native PipeWire clients without
// pipewire-pulse. On a PulseAudio desktop (or without pw-dump), query
// libpulse directly. Neither backend connects an input or monitor source.
func (ActivityMonitor) watchActivity(ctx context.Context, report func(bool, bool)) {
	for ctx.Err() == nil {
		if !watchPipeWire(ctx, report) {
			pollActivity(ctx, report, pulseActivity)
			return
		}
		report(false, false)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func watchPipeWire(ctx context.Context, report func(bool, bool)) bool {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, "pw-dump", "-m", "-N")
	stdout, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		cancel()
		return false
	}
	defer cmd.Wait()
	defer cancel()
	decoder := json.NewDecoder(stdout)
	graph := make(pipeGraph)
	ready := false
	for {
		var batch []pipeObject
		if decoder.Decode(&batch) != nil {
			return ready
		}
		ready = true
		report(graph.update(batch), true)
	}
}

// pw-dump -m emits an initial snapshot and batches of changed objects.
// Native clients often have the PID only on the client, Pulse clients on
// the node. Keep just the fields needed to decide whether audio is active.
type pipeObject struct {
	ID   int
	Type string
	Info *struct {
		State string
		Props struct {
			Class  string      `json:"media.class"`
			Card   json.Number `json:"alsa.card"`
			Device json.Number `json:"alsa.device"`
			CardID string      `json:"alsa.id"`
			PID    json.Number `json:"application.process.id"`
			Client json.Number `json:"client.id"`
			Name   string      `json:"application.name"`
		}
		Params struct {
			Props []struct {
				Mute           bool
				ChannelVolumes []float64
			}
		}
	}
}

type pipeGraph map[int]pipeObject

func (g pipeGraph) update(batch []pipeObject) bool {
	for _, o := range batch {
		if o.Info == nil || (o.Type != "PipeWire:Interface:Client" && o.Info.Props.Class != "Stream/Output/Audio") {
			delete(g, o.ID)
			continue
		}
		g[o.ID] = o
	}
	for _, o := range g {
		i := o.Info
		if i.Props.Class != "Stream/Output/Audio" || i.State != "running" {
			continue
		}
		pid := i.Props.PID.String()
		if pid == "" {
			id, _ := strconv.Atoi(i.Props.Client.String())
			if client := g[id].Info; client != nil {
				pid = client.Props.PID.String()
			}
		}
		if ownStream(pid, i.Props.Name) {
			continue
		}
		muted := false
		for _, p := range i.Params.Props {
			if p.Mute || silentChannels(p.ChannelVolumes) {
				muted = true
				break
			}
		}
		if !muted {
			return true
		}
	}
	return false
}

func ownStream(pid, name string) bool {
	return pid == strconv.Itoa(os.Getpid()) || name == "MixYun"
}

func silentChannels[T float64 | uint32](volumes []T) bool {
	for _, v := range volumes {
		if v > 0 {
			return false
		}
	}
	return len(volumes) > 0
}

// pa_sink_input_info through has_volume, with pa_cvolume's 32 channels.
type paSinkInputInfo struct {
	index               uint32
	name                *byte
	owner, client, sink uint32
	spec                paSampleSpec
	channels            paChannelMap
	volume              struct {
		channels uint8
		values   [32]uint32
	}
	bufferUsec, sinkUsec uint64
	resampler, driver    *byte
	mute                 int32
	props                uintptr
	corked, hasVolume    int32
}

var (
	paListInputs  func(c, callback, user uintptr) uintptr
	paProperty    func(props uintptr, key *byte) *byte
	inputCallback uintptr
	// A callback is registered once, and reads only during pulseQuery.
	inputMu                    sync.Mutex
	inputActive, inputComplete bool
)

func registerInputs(lib uintptr) {
	purego.RegisterLibFunc(&paListInputs, lib, "pa_context_get_sink_input_info_list")
	purego.RegisterLibFunc(&paProperty, lib, "pa_proplist_gets")
	inputCallback = purego.NewCallback(func(c uintptr, i *paSinkInputInfo, eol int32, user uintptr) {
		if eol != 0 {
			inputComplete = eol > 0
			return
		}
		if i == nil || i.corked != 0 || i.mute != 0 || i.props == 0 || i.client == ^uint32(0) {
			return
		}
		if i.hasVolume != 0 && silentChannels(i.volume.values[:min(int(i.volume.channels), 32)]) {
			return
		}
		prop := func(key string) string { return cString(paProperty(i.props, cstr(key))) }
		if !ownStream(prop("application.process.id"), prop("application.name")) {
			inputActive = true
		}
	})
}

func pulseActivity() (bool, bool) {
	inputMu.Lock()
	defer inputMu.Unlock()
	inputActive, inputComplete = false, false
	_, ok := pulseQuery(func(c uintptr) uintptr { return paListInputs(c, inputCallback, 0) })
	return inputActive, ok && inputComplete
}
