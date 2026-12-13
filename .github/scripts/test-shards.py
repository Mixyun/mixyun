import concurrent.futures
import json
import os
from pathlib import Path
import re
import subprocess
import sys


def split(names, history):
    groups = [[], []]
    loads = [0, 0]
    for name in sorted(names, key=lambda item: -history.get(item, 0.3)):
        index = loads.index(min(loads))
        groups[index].append(name)
        loads[index] += max(0.01, history.get(name, 0.3))
    return groups


def output(*args):
    return subprocess.check_output(args, text=True).splitlines()


def main():
    directory = Path(os.environ['RUNNER_TEMP']) / 'mixyun-tests'
    directory.mkdir(exist_ok=True)
    tool = directory / 'gotest.exe'
    subprocess.run(['go', 'build', '-o', tool, './tools/gotest'], check=True)
    ui, = output('go', 'list', './cmd/mixyun')
    packages = output('go', 'list', './...')
    packages.remove(ui)
    names = [name for name in output('go', 'test', ui, '-list', '.')
             if re.fullmatch(r'(Test|Fuzz|Example)\w*', name)]
    if len(names) < 2 or len(set(names)) != len(names):
        raise RuntimeError('Invalid UI test discovery')
    cache = Path('.ci-timings/ui.json')
    history = json.loads(cache.read_text()) if cache.exists() else {}
    groups = split(names, history)
    jobs = {'core': packages}
    for index, group in enumerate(groups):
        jobs[f'ui-{index}'] = [ui, '-run', '^(' + '|'.join(group) + ')$', '-count=1']

    def run(key):
        path = directory / (key + '.jsonl')
        path.unlink(missing_ok=True)
        env = dict(os.environ, MIXYUN_TEST_TIMINGS=str(path))
        return subprocess.call([tool, *jobs[key]], env=env)

    with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
        results = list(pool.map(run, jobs))
    records = [json.loads(line) for path in directory.glob('*.jsonl')
               for line in path.read_text(encoding='utf-8').splitlines()]
    observed = {row['Test']: row['Elapsed'] for row in records
                if row['Package'] == ui and row['Test']}
    slow = sorted((row for row in records if row['Test']), key=lambda row: -row['Elapsed'])
    with open(os.environ['GITHUB_STEP_SUMMARY'], 'a', encoding='utf-8') as summary:
        print(f'### UI shards: {len(groups[0])} + {len(groups[1])} tests\n', file=summary)
        print('| Slowest tests | Seconds |\n|---|---:|', file=summary)
        for row in slow[:20]:
            print(f"| `{row['Package']}.{row['Test']}` | {row['Elapsed']:.2f} |", file=summary)
    if any(results) or set(observed) != set(names):
        print('Shard exits:', results, 'missing:', sorted(set(names) - set(observed)), file=sys.stderr)
        return 1
    cache.parent.mkdir(exist_ok=True)
    cache.write_text(json.dumps(observed))
    return 0


if __name__ == '__main__':
    sys.exit(main())
