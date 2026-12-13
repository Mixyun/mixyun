import argparse
import atexit
import json
import os
import struct
import subprocess
import tempfile
import time
import wave
from pathlib import Path

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
mode = parser.add_mutually_exclusive_group()
mode.add_argument("--online", action="store_true")
mode.add_argument("--play", action="store_true")
mode.add_argument("--startup", action="store_true")
args = parser.parse_args()
online = args.online
run = Path(tempfile.mkdtemp(prefix="mixyun-a1-"))
print(run, flush=True)
music = run / "music"
music.mkdir()


def cleanup():
    for generated in [
        run / "mixyun-a1",
        music / "Baseline0.wav",
        music / "Baseline1.wav",
    ]:
        generated.unlink(missing_ok=True)


atexit.register(cleanup)
for number, sign in enumerate([] if online else [1, -1]):
    song = music / f"Baseline{number}.wav"
    with wave.open(str(song), "wb") as output:
        output.setparams((1, 2, 48000, 0, "NONE", "NONE"))
        second = struct.pack("<h", sign * 2048) * 48000
        for _ in range(5400 if number else 30):
            output.writeframesraw(second)
    song.with_suffix(".lrc").write_text(
        "".join(f"[{i // 60:02}:{i % 60:02}.00]Line {i}\n" for i in range(3700))
    )

overlay = {}


def patch(name, old, new):
    original = str(root / name)
    copy = run / name.replace("/", "_")
    text = Path(overlay.get(original, original)).read_text()
    if text.count(old) != 1:
        raise RuntimeError(f"Expected one instrumentation point in {name}: {old}")
    copy.write_text(text.replace(old, new))
    overlay[original] = str(copy)


patch("internal/app/secrets.go", '"sync"', '"sync"\n "bytes"')
patch("internal/app/secrets.go", "keep: mygo.Secrets,", "keep: &a1Secrets,")
patch(
    "internal/app/secrets.go",
    "type keeper = SecretKeeper",
    """type keeper = SecretKeeper

type a1Keeper struct { entries sync.Map }
var a1Secrets a1Keeper

func (store *a1Keeper) Get(key string) ([]byte, error) {
    value, ok := store.entries.Load(key)
    if !ok {
        return nil, mygo.ErrSecretNotFound
    }
    return bytes.Clone(value.([]byte)), nil
}

func (store *a1Keeper) Set(key string, value []byte) error {
    store.entries.Store(key, bytes.Clone(value))
    return nil
}

func (store *a1Keeper) Delete(key string) error {
    store.entries.Delete(key)
    return nil
}""",
)

for name, anchor, stage in [
    ("main", "func main() {", "main"),
    ("main", "a, err := app.New(app.Options{", "new"),
    ("main", "if stop, err := a.StartPerformance(); err != nil {", "initialized"),
    ("main", "a.Bind()", "bind"),
    ("main", "a.Start()", "ready"),
    ("native", "registerFonts()", "fonts"),
    ("native", "s := newShell(a, a.GoPlayer())", "shell"),
    ("native", "s.inv = s.svc.Addons.List()", "addons"),
    ("native", "s.themeCommands = s.themeCommands[:0]", "inventory"),
    ("native", "s.restyle()\n\ts.syncPlugins()", "style"),
    ("native", "s.syncPlugins()", "plugins"),
    ("native", "s.lk = newLook(s.set, s.inv.Themes, dark, s.artColor, file)", "look"),
    ("native", "switch {\n\tcase follow:", "appearance"),
    ("native", "s.art.phosphor = s.lk.fx.phosphor", "styled"),
    ("native", "s.panel = shownPanel(s.set.Panel)", "panel"),
    ("native", "s.attach(mygo.NewWindow(mygo.WindowOptions{", "window"),
    ("native", "fitOnScreen(s.win)", "created"),
]:
    marker = f'a1Mark("{stage}")'
    if stage in {"addons", "inventory", "style", "plugins"}:
        marker = f"if first {{ {marker} }}"
    if stage in {"look", "appearance", "styled"}:
        marker = f"if a1Frames.Load() == 0 {{ {marker} }}"
    replacement = anchor + "\n" + marker if stage == "main" else marker + "\n" + anchor
    patch(f"cmd/mixyun/{name}.go", anchor, replacement)

patch(
    "cmd/mixyun/main.go",
    "if !mygo.App.RequestSingleInstanceLock() {",
    'mygo.App.SetName("Mixyun A1 " + os.Getenv("A1_MODE"))\n\tif !mygo.App.RequestSingleInstanceLock() {',
)
patch(
    "cmd/mixyun/native.go",
    "s.captureFromEnv()",
    "s.captureFromEnv()\n\tgo s.measureA1()",
)
patch(
    "cmd/mixyun/shell.go", "s.art.startFrame()", 'if a1Frames.Add(1)==1 { a1Mark("view") }\n\ts.art.startFrame()'
)
patch(
    "cmd/mixyun/topbar.go",
    "focused := s.searchBox.Focused(c)",
    "focused := s.searchBox.Focused(c)\n\tif focused {a1Focus.Store(true)}",
)
patch(
    "cmd/mixyun/lyricsstageline.go",
    "active := a.synced && a.index == a.active",
    "active := a.synced && a.index == a.active\n\tif active {a1Line.Store(int64(a.index))}",
)
patch(
    "cmd/mixyun/tracks.go",
    "lead.Label(label)",
    """lead.Label(label)
        if i==0 && (key=="results" || key=="computer-results") && lead.LayoutBounds().W>0 && s.router.Path()=="/search" {a1Row.Store(s.router.Location())}""",
)
patch(
    "internal/app/native.go",
    "Render:   render,",
    """Render: func(buffer []float32, channels int){
            render(buffer,channels)
            A1Samples.Add(int64(len(buffer)/channels))
            for _,sample:=range buffer {
                if sample>0.001 || sample< -0.001 {
                    sign:=int64(1);if sample<0 {sign=-1}
                    if A1Sign.Swap(sign)!=sign {A1Time.Store(time.Now().UnixNano())}
                    break
                }
            }
            clear(buffer)
        },""",
)
patch("internal/app/native.go", '"sync"', '"sync"\n "sync/atomic"')
patch(
    "internal/app/native.go",
    "var errNoNative",
    """var A1Sign,A1Time,A1Samples atomic.Int64
func (a *App) A1Engine() *audio.Engine { return a.nativeEngine() }
var errNoNative""",
)
patch(
    "internal/app/native.go",
    "chosen := a.chosenOutput()",
    '''chosen := a.chosenOutput()
    log.Printf("A1 output open rate=%d channels=%d default=%t", rate, channels, chosen.ID == "")''',
)
patch(
    "internal/app/native.go",
    "a.outputMoved(chosen, fallback)",
    'log.Printf("A1 output moved fallback=%t", fallback); a.outputMoved(chosen, fallback)',
)
patch("internal/player/playback.go", '"log"', '"log"\n "runtime"')
patch(
    "internal/player/playback.go",
    "func (p *Player) Seek(t time.Duration) {",
    '''func (p *Player) Seek(t time.Duration) {
    pc, _, line, _ := runtime.Caller(1)
    log.Printf("A1 seek requested target=%v caller=%s:%d", t, runtime.FuncForPC(pc).Name(), line)''',
)
patch("internal/audio/deck.go", '"fmt"', '"fmt"\n "log"')
patch(
    "internal/audio/deck.go",
    "d.seekTo = t",
    'log.Printf("A1 deck seek target=%v", t)\n d.seekTo = t',
)
patch(
    "internal/audio/deck.go",
    "d.hz.Store(Rate)",
    'log.Printf("A1 deck start=%v", start)\n d.hz.Store(Rate)',
)
patch(
    "internal/audio/engine.go",
    "func (e *Engine) Position() time.Duration {",
    '''func (e *Engine) A1Clock() (position time.Duration, start, read, heard, rate int64) {
        e.mu.Lock()
        defer e.mu.Unlock()
        if deck := e.decks[e.active]; deck != nil {
            ring := deck.ring.Load()
            return e.position(), ring.start, ring.read.Load(), deck.heard(), deck.hz.Load()
        }
        return
    }
    func (e *Engine) Position() time.Duration {''',
)
overlay[str(root / "cmd/mixyun/a1.go")] = str(root / "scripts/a1.go.txt")
manifest = run / "overlay.json"
manifest.write_text(json.dumps({"Replace": overlay}))
binary = run / "mixyun-a1"
subprocess.run(
    ["go", "build", "-overlay", str(manifest), "-o", str(binary), "./cmd/mixyun"],
    cwd=root,
    check=True,
)


def launch(mode, profile):
    settings = profile / "data/settings.json"
    if not settings.exists():
        settings.parent.mkdir(parents=True, exist_ok=True)
        disabled = ["spotify", "youtube", "podcasts"]
        if not online:
            disabled.extend(["youtubeMusic", "netease"])
        settings.write_text(
            json.dumps(
                {"musicFolders": [str(music)], "volume": 0.75, "sourcesOff": disabled}
            )
        )
    output = profile / (mode + ".log")
    env = dict(
        os.environ,
        MIXMUSIC_DATA_DIR=str(profile),
        A1_MODE=mode,
        A1_MUSIC=str(music),
        A1_LOG=str(output),
    )
    env.pop("MIXMUSIC_SILENT", None)
    env["A1_START"] = str(time.time_ns())
    process = subprocess.Popen(
        [binary], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL
    )
    print(mode, profile, process.pid, flush=True)
    offset = 0
    deadline = time.monotonic() + (3900 if mode == "play" else 150)
    while True:
        if time.monotonic() > deadline:
            process.terminate()
            raise TimeoutError(mode)
        if output.exists():
            text = output.read_text()
            if len(text) > offset:
                print(text[offset:], end="", flush=True)
                offset = len(text)
        if process.poll() is not None:
            break
        time.sleep(0.25)
    if process.returncode or not output.exists():
        raise RuntimeError(output)
    results = output.read_text()
    if "complete" not in results or "timeout" in results or "timing anomaly" in results:
        raise RuntimeError(output)


if online:
    launch("online", run / "online")
elif args.play:
    launch("play", run / "play")
else:
    for number in range(5):
        profile = run / str(number)
        launch("fresh", profile)
        time.sleep(1)
        launch("warm", profile)
        time.sleep(1)
    if not args.startup:
        launch("play", run / "4")
