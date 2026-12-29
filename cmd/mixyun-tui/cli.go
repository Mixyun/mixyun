package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/core/control"
	"github.com/fzn0x/mixmusic/internal/core/paths"
	"github.com/fzn0x/mixmusic/internal/media"
)

const usage = `Usage of mixyun:
       mixyun [tui | daemon | --version | --help]
       mixyun status | queue | play | pause | next | previous [--json]
       mixyun watch [--json]                     # snapshot and changes as JSON lines
       mixyun queue list | queue add ID... | queue next ID... [--json] (up to 50 IDs)
       mixyun queue remove INDEX | queue move FROM TO [--json]
       Queue edits take zero-based upcoming indices or @UID from queue --json.
       mixyun volume PERCENT | seek SECONDS [--json]
       mixyun lyrics [--json]
       mixyun liked | like | unlike [--id TRACK_ID] [--json]
       mixyun playlist create TITLE | playlist add LOCAL_ID [--id TRACK_ID] [--json]
       mixyun auto-pause [on | off] [--json]
       mixyun quality [best | saver] [--json]
       mixyun devices | device ID | device default [--json]
       Likes and playlist writes are local. Omit --id for the current song.
       mixyun playlists [--offset N] [--limit 1..100] [--json]
       mixyun playlist ID [--offset N] [--limit 1..100] [--json]
       mixyun search QUERY [--source SOURCE] [--limit 1..100] [--json]
       mixyun sources [--json]
       mixyun play --id ID | play --query QUERY [--source SOURCE] [--json]

Start a desktop, TUI or foreground daemon first. Sources: youtube,
spotify, jellyfin, file, navidrome, or enabled plugin
sources listed by "mixyun sources" (plugin:<plugin>/<source>). A query plays the first result.
`

func parseCommand(args []string) (control.Request, error) {
	var r control.Request
	if len(args) == 0 {
		return r, errors.New("missing command")
	}
	if strings.HasPrefix(args[0], "playlist-") {
		return r, errors.New("use playlist followed by a subcommand")
	}
	if strings.HasPrefix(args[0], "queue-") {
		return r, errors.New("use queue followed by a subcommand")
	}
	r.Command = args[0]
	args = args[1:]
	switch r.Command {
	case "watch":
		if len(args) != 0 {
			return r, errors.New("watch takes no arguments")
		}
		return r, nil
	case "auto-pause", "quality", "device", "devices":
		if len(args) == 0 && r.Command != "device" {
			return r, r.Validate()
		}
		if len(args) != 1 || r.Command == "devices" || strings.TrimSpace(args[0]) == "" {
			return r, errors.New("expected one audio setting")
		}
		r.Argument = strings.TrimSpace(args[0])
		return r, r.Validate()
	case "like", "liked", "unlike":
		return libraryTrack(r, args)
	case "queue":
		return parseQueue(args)
	case "volume", "seek":
		if len(args) != 1 {
			return r, errors.New("expected one number")
		}
		v, err := strconv.ParseFloat(args[0], 64)
		if err != nil {
			return r, errors.New("invalid number")
		}
		r.Value = v
		return r, r.Validate()
	case "search":
		if len(args) == 0 {
			return r, errors.New("missing query")
		}
		r.Query = strings.TrimSpace(args[0])
		args = args[1:]
	case "playlist":
		if len(args) > 0 && (args[0] == "create" || args[0] == "add") {
			if len(args) < 2 {
				return r, errors.New("missing playlist title or ID")
			}
			r.Command = "playlist-" + args[0]
			r.Argument = strings.TrimSpace(args[1])
			if r.Command == "playlist-add" {
				return libraryTrack(r, args[2:])
			}
			if len(args) != 2 {
				return r, errors.New("expected one playlist title")
			}
			return r, r.Validate()
		}
		if len(args) == 0 {
			return r, errors.New("missing playlist ID")
		}
		r.ID = strings.TrimSpace(args[0])
		args = args[1:]
	}
	seen := map[string]bool{}
	for len(args) > 0 {
		key := args[0]
		if len(args) < 2 || seen[key] || strings.TrimSpace(args[1]) == "" {
			return r, fmt.Errorf("invalid argument %q", key)
		}
		seen[key] = true
		value := strings.TrimSpace(args[1])
		args = args[2:]
		switch key {
		case "--source":
			r.Source = media.Source(value)
		case "--id":
			r.ID = value
		case "--query":
			if r.Command != "play" {
				return r, errors.New("--query requires play")
			}
			r.Query = value
		case "--limit":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return r, errors.New("invalid limit")
			}
			r.Limit = n
		case "--offset":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return r, errors.New("invalid offset")
			}
			r.Offset = n
		default:
			return r, fmt.Errorf("unexpected argument %q", key)
		}
	}
	return r, r.Validate()
}

func libraryTrack(r control.Request, args []string) (control.Request, error) {
	if len(args) != 0 {
		if len(args) != 2 || args[0] != "--id" || strings.TrimSpace(args[1]) == "" {
			return r, errors.New("expected --id TRACK_ID or no track argument")
		}
		r.ID = strings.TrimSpace(args[1])
	}
	return r, r.Validate()
}

func command(ctx context.Context, args []string, out, errOut io.Writer) int {
	asJSON := false
	var words []string
	for _, arg := range args {
		if arg == "--json" {
			asJSON = true
		} else {
			words = append(words, arg)
		}
	}
	r, err := parseCommand(words)
	code := 2
	var response control.Response
	if err == nil {
		code = 1
		var dirs paths.Dirs
		dirs, err = paths.Resolve()
		if err == nil && r.Command == "watch" {
			enc := json.NewEncoder(out)
			err = control.Watch(ctx, dirs.Data, func(res control.Response) error {
				if asJSON {
					return enc.Encode(res)
				}
				return writeStatus(out, res)
			})
			if errors.Is(err, context.Canceled) {
				return 0
			}
		} else if err == nil {
			response, err = control.Call(ctx, dirs.Data, r)
		}
	}
	if err != nil {
		response = control.Response{Error: err.Error()}
	}
	if asJSON {
		if err := json.NewEncoder(out).Encode(response); err != nil {
			return 1
		}
	} else if !response.OK {
		fmt.Fprintln(errOut, "mixyun:", response.Error)
	} else if response.Liked != nil {
		fmt.Fprintf(out, "liked: %t\t%s\n", *response.Liked, response.Tracks[0].ID)
	} else if response.AutoPause != nil {
		if *response.AutoPause {
			fmt.Fprintln(out, "on")
		} else {
			fmt.Fprintln(out, "off")
		}
	} else if response.Quality != "" {
		fmt.Fprintln(out, response.Quality)
	} else if response.Output != nil {
		id := response.Output.ID
		if id == "" {
			id = "default"
		}
		fmt.Fprintln(out, "selected:", id)
		if r.Command == "devices" {
			for _, d := range response.Devices {
				fmt.Fprintf(out, "%s\t%s\tdefault=%t\n", d.ID, d.Name, d.Default)
			}
		}
	} else if pl := response.Playlist; pl != nil && r.Command != "playlist" {
		fmt.Fprintf(out, "%s\t%s\t%d\n", pl.ID, pl.Title, pl.TrackCount)
	} else if r.Command == "lyrics" && response.Lyrics != nil {
		writeLyric(out, response.Lyrics)
	} else if r.Command == "sources" {
		for _, src := range response.Sources {
			fmt.Fprintf(out, "%s\t%s\n", src.ID, src.Name)
		}
	} else if r.Command == "playlists" {
		for _, playlist := range response.Playlists {
			fmt.Fprintf(out, "%s\t%s\t%d\n", playlist.ID, playlist.Title, playlist.TrackCount)
		}
	} else if r.Command == "search" || r.Command == "queue" || r.Command == "playlist" {
		for index, track := range response.Tracks {
			if r.Command == "queue" && len(words) > 1 {
				fmt.Fprintf(out, "%d\t", index)
			}
			fmt.Fprintf(out, "%s\t%s\t%s\n", track.ID, track.Title, track.Artist)
		}
		if len(response.Failed) > 0 {
			fmt.Fprintln(errOut, "Unavailable sources:", response.Failed)
		}
	} else if response.Status != nil {
		if writeStatus(out, response) != nil {
			return 1
		}
	}
	if !response.OK {
		return code
	}
	return 0
}

func writeStatus(out io.Writer, response control.Response) error {
	st := response.Status
	state := "paused"
	switch {
	case st.Error != "":
		state = "error"
	case st.Loading:
		state = "loading"
	case st.Waiting:
		state = "waiting"
	case st.Playing:
		state = "playing"
	case st.Track == nil:
		state = "idle"
	}
	line := fmt.Sprintf("%s · %s · %d%%", response.Instance, state, st.Volume)
	if st.Track != nil {
		line += fmt.Sprintf(" · %s — %s (%s) · %.1fs", st.Track.Title, st.Track.Artist, st.Track.ID, float64(st.Position)/1000)
	}
	_, err := fmt.Fprintln(out, line)
	return err
}

// writeLyric prints the current lyric line of a track beside the player's
// position, or why there is none; --json has the same states.
func writeLyric(out io.Writer, l *control.Lyric) {
	switch l.State {
	case control.LyricSynced:
		text := l.Line
		if text == "" {
			text = "♪"
		}
		fmt.Fprintf(out, "%.1fs\t%s\n", float64(l.PositionMs)/1000, text)
	case control.LyricUnsynced:
		fmt.Fprintln(out, "unsynced lyrics")
	case control.LyricInstrumental:
		fmt.Fprintln(out, "instrumental")
	case control.LyricNone:
		fmt.Fprintln(out, "no lyrics")
	case control.LyricNoTrack:
		fmt.Fprintln(out, "no track")
	case control.LyricTrackChanged:
		fmt.Fprintln(out, "track changed")
	default:
		fmt.Fprintln(out, l.State)
	}
}

func parseQueue(args []string) (control.Request, error) {
	r := control.Request{Command: "queue"}
	if len(args) == 0 || len(args) == 1 && args[0] == "list" {
		return r, nil
	}
	if len(args) > 2 && (args[0] == "add" || args[0] == "next") {
		ids := args[1:]
		r = control.Request{Command: "batch-" + args[0], IDs: &ids}
		return r, r.Validate()
	}
	if len(args) == 2 && (args[0] == "add" || args[0] == "next") {
		r.Command = "queue-" + args[0]
		r.ID = args[1]
		return r, r.Validate()
	}
	if !(len(args) == 2 && args[0] == "remove" || len(args) == 3 && args[0] == "move") {
		return r, errors.New("expected queue list, add ID, next ID, remove INDEX or move FROM TO")
	}
	r.Command = "queue-" + args[0]
	var err error
	r.Index, r.UID, err = parseEntry(args[1])
	if err == nil && len(args) == 3 {
		r.To, r.ToUID, err = parseEntry(args[2])
	}
	return r, err
}

func parseEntry(arg string) (int, string, error) {
	if uid, ok := strings.CutPrefix(arg, "@"); ok && uid != "" {
		return 0, uid, nil
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 0 {
		return 0, "", errors.New("expected a non-negative index or @UID")
	}
	return n, "", nil
}
