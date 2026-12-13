from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
import json
import os
import statistics
import subprocess


def api(path):
    return json.loads(subprocess.check_output(['gh', 'api', f"repos/{os.environ['GITHUB_REPOSITORY']}/actions/{path}"]))


def timestamp(value):
    return datetime.fromisoformat(value.replace('Z', '+00:00'))


def first(run):
    if run['run_attempt'] > 1:
        return api(f"runs/{run['id']}/attempts/1")
    return run


def jobs(run):
    return api(f"runs/{run['id']}/attempts/1/jobs?per_page=100")['jobs']


def report(now):
    start = now - timedelta(days=14)
    runs = []
    for page in range(1, 11):
        data = api(f'workflows/ci.yml/runs?event=pull_request&created=%3E%3D{start.date()}&per_page=100&page={page}')
        runs.extend(data['workflow_runs'])
        if len(data['workflow_runs']) < 100:
            break
    with ThreadPoolExecutor(4) as pool:
        completed = [run for run in pool.map(first, runs) if run['conclusion'] in ('success', 'failure', 'timed_out')]
        completed.sort(key=lambda run: run['id'], reverse=True)
        sampled = [run for run in completed if timestamp(run['created_at']) >= start][:200]
        details = dict(zip((run['id'] for run in sampled), pool.map(jobs, sampled)))
        print(f'更新于 {now:%Y-%m-%d %H:%M} UTC · #110\n')
        print('| PR 首轮 | 样本 | 通过率 | 中位耗时 | 首任务等待中位数 |')
        print('|---|---:|---:|---:|---:|')
        for week in range(2):
            end = now - timedelta(days=7 * week)
            sample = [run for run in completed if end - timedelta(days=7) <= timestamp(run['created_at']) < end]
            label = ['近 7 天', '前 7 天'][week]
            if not sample:
                print(f'| {label} | 0 | — | — | — |')
                continue
            rate = sum(run['conclusion'] == 'success' for run in sample) / len(sample)
            def median(key):
                return statistics.median((timestamp(run[key]) - timestamp(run['created_at'])).total_seconds() for run in sample)
            waits = []
            for run in sample:
                starts = [timestamp(job['started_at']) for job in details.get(run['id'], []) if job['started_at'] and job['conclusion'] != 'skipped']
                if starts:
                    waits.append((min(starts) - timestamp(run['created_at'])).total_seconds())
            wait = f'{statistics.median(waits):.0f} 秒' if waits else '—'
            print(f"| {label} | {len(sample)} | {rate:.1%} | {median('updated_at') / 60:.1f} 分 | {wait} |")
        recent = sorted((run for run in completed if timestamp(run['created_at']) >= now - timedelta(days=7)), key=lambda run: run['id'], reverse=True)[:100]
        failures = Counter()
        durations = Counter()
        for run in recent:
            group = details[run['id']]
            for job in group:
                if job['conclusion'] in ('failure', 'timed_out'):
                    failures[job['name']] += 1
                if job['started_at'] and job['completed_at'] and job['conclusion'] != 'skipped':
                    durations[job['name']] += (timestamp(job['completed_at']) - timestamp(job['started_at'])).total_seconds()
        print(f'\n### 近 7 天最近 {len(recent)} 轮 · 累计任务用时前十及所有失败项\n')
        print('| 任务 | 失败次数 | 运行分钟 |\n|---|---:|---:|')
        for name in dict.fromkeys([name for name, _ in durations.most_common(10)] + list(failures)):
            print(f'| {name} | {failures[name]} | {durations[name]/60:.1f} |')
        print('\n仅统计 CI 工作流，排除取消和未完成的首轮。等待按最近 200 轮首个任务实际启动时间计算。运行分钟不等于计费分钟。Go 分片任务摘要列出最慢的 20 个测试。')


if __name__ == '__main__':
    report(datetime.now(timezone.utc))
