#!/usr/bin/env python3
"""Compare Linux preview executables in an already isolated Wayland session.

Example: python3 tools/wayland-bench.py --display /path/to/test-socket old new
Writes JSON lines. Each pair gets fresh XDG roots; the second launch reuses
only the first launch's caches. The measured milestone is a client buffer
attachment, not display scanout. No system caches are cleared.
"""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time


def snapshot(pid):
    fields = {}
    for line in Path(f'/proc/{pid}/smaps_rollup').read_text().splitlines():
        key, _, value = line.partition(':')
        if key in ('Rss', 'Pss', 'Private_Clean', 'Private_Dirty'):
            fields[key] = int(value.split()[0])
    return dict(rss_kib=fields['Rss'], pss_kib=fields['Pss'],
                uss_kib=fields['Private_Clean'] + fields['Private_Dirty'])


def sample(binary, display, root, mode, settle):
    state = root / mode
    state.mkdir(mode=0o700)
    env = dict(os.environ, MIXMUSIC_PREVIEW='1', MIXMUSIC_SILENT='1',
               MIXMUSIC_DATA_DIR=str(state / 'profile'), XDG_RUNTIME_DIR=str(state),
               XDG_CACHE_HOME=str(root / 'cache'), XDG_DATA_HOME=str(state / 'data'),
               XDG_CONFIG_HOME=str(state / 'config'), WAYLAND_DISPLAY=str(display),
               GSK_DEBUG='renderer', WAYLAND_DEBUG='client', GDK_BACKEND='wayland', MYGO_FRAME_STATS='all',
               DBUS_SESSION_BUS_ADDRESS='unix:path=' + str(state / 'no-bus'))
    for name in list(env):
        if name.startswith('MIXMUSIC_CAPTURE') or name in ('DISPLAY', 'WAYLAND_SOCKET'):
            del env[name]
    trace = state / 'trace'
    with trace.open('wb') as out, trace.open('rb') as log:
        start = time.monotonic()
        proc = subprocess.Popen([binary], env=env, stdout=out, stderr=out)
        try:
            data = b''
            while b'.attach(wl_buffer' not in data:
                if proc.poll() is not None or time.monotonic() - start > 30:
                    raise RuntimeError(f'{binary}: no Wayland buffer in 30s (exit {proc.poll()})')
                data = data[-32:] + log.read()
                if b'.attach(wl_buffer' not in data:
                    time.sleep(0.002)
            elapsed = time.monotonic() - start
            time.sleep(settle)
            stats = snapshot(proc.pid)
            text = trace.read_text(errors='replace')
            presents = re.findall(r'present ([0-9.]+) \(drawn on the (GPU|CPU)', text)
            renderers = re.findall(r"Using renderer '([^']+)' for surface 'GdkWaylandToplevel'", text)
            if not presents:
                raise RuntimeError(f'{binary}: no MyGo frame statistics')
            return dict(binary=str(binary), cache=mode, attach_ms=round(elapsed*1000, 1),
                        sample_after_attach_s=settle, **stats,
                        max_present_ms=max(float(ms) for ms, _ in presents),
                        mygo_gpu=any(device == 'GPU' for _, device in presents),
                        gsk_renderer=renderers[0] if renderers else None,
                        gsk_warning='Failed to realize renderer' in text)
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--display', required=True, type=Path)
    parser.add_argument('--rounds', type=int, default=10)
    parser.add_argument('--settle', type=float, default=10)
    parser.add_argument('binaries', type=Path, nargs='+')
    parser.add_argument('--allow-desktop', action='store_true',
                        help='allow temporary windows on the current desktop')
    args = parser.parse_args()
    if args.rounds < 1 or args.settle < 0:
        parser.error('expected positive rounds and nonnegative settle')
    display = args.display.resolve()
    current = Path(os.environ.get('XDG_RUNTIME_DIR', '/')) / os.environ.get('WAYLAND_DISPLAY', 'wayland-0')
    if not display.is_socket() or (display == current.resolve() and not args.allow_desktop):
        parser.error('provide a separate test compositor socket')
    for i in range(args.rounds):
        for binary in args.binaries[::(-1 if i % 2 else 1)]:
            with tempfile.TemporaryDirectory(prefix='mixyun-bench-') as temp:
                for mode in ('cold', 'warm'):
                    row = sample(binary.resolve(), display, Path(temp), mode, args.settle)
                    print(json.dumps(dict(round=i+1, **row)), flush=True)


if __name__ == '__main__':
    main()
