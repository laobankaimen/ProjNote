#!/usr/bin/env python3
"""Exercise periods, shared people, timeline, CSV, purge and optional v0.6 upgrade in private data."""
import argparse
import csv
import io
import json
from pathlib import Path
import socket
import sqlite3
import struct
import tempfile
import urllib.parse
import zlib
from smoke_v02 import BinaryServer


def port():
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        return sock.getsockname()[1]


def png():
    def chunk(kind, value):
        return struct.pack('!I', len(value)) + kind + value + struct.pack('!I', zlib.crc32(kind + value))
    return b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('!IIBBBBB', 1, 1, 8, 6, 0, 0, 0)) + chunk(b'IDAT', zlib.compress(b'\x00\x33\x66\x99\xff')) + chunk(b'IEND', b'')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary')
    parser.add_argument('--previous', help='Optional schema10 binary to verify real upgrade and its protection backup')
    args = parser.parse_args()
    binary = str(Path(args.binary).resolve(strict=True))
    with tempfile.TemporaryDirectory(prefix='projnote-v07-') as tmp:
        root = Path(tmp) / 'data'
        old = None
        if args.previous:
            previous = BinaryServer(str(Path(args.previous).resolve(strict=True)), root, port())
            try:
                previous.start()
                p = previous.api('POST', '/api/projects', {'name': '升级前项目'}, 201)
                member = previous.api('POST', f'/api/projects/{p["id"]}/members', {'name': '共享成员'}, 201)
                draft = previous.api('POST', '/api/project-daily-logs/generate', {'project_id': p['id'], 'log_date': '2026-12-01'})
                draft['content'] = '升级前人工确认的日报正文'
                old = previous.api('POST', '/api/project-daily-logs', draft, 201)
                previous.stop()
                with sqlite3.connect(root / 'app.db') as db:
                    assert db.execute('PRAGMA user_version').fetchone()[0] == 10
            finally:
                previous.cleanup()
        server = BinaryServer(binary, root, port())
        try:
            server.start()
            health = server.api('GET', '/api/health')
            assert health['version'] == '0.7.0-dev', health
            if old:
                restored = server.get('project-daily-logs', old['id'])
                assert restored['period_type'] == 'day'
                for key in ('content', 'source_snapshot', 'version'):
                    assert restored[key] == old[key], key
                backups = server.api('GET', '/api/backups')
                protected = [b for b in backups['items'] if b.get('protected')]
                assert protected, backups
                server.cli('--verify-backup', root / 'backups' / protected[0]['name'])
            else:
                member = server.api('POST', '/api/members', {'name': '共享成员'}, 201)
            pid = server.api('POST', '/api/projects', {'name': '周期明细项目', 'member_ids': [member['id']]}, 201)['id']
            roster = server.api('GET', f'/api/projects/{pid}/members')
            assert roster['items'][0]['id'] == member['id']
            for period_type in ('day', 'week', 'month'):
                entry = server.api('POST', '/api/team-daily-entries', {'project_id': pid, 'member_id': member['id'], 'log_date': '2026-12-02', 'period_type': period_type, 'content': f'{period_type}完成工作\n保留换行'}, 201)
                assert entry['period_type'] == period_type
                draft = server.api('POST', '/api/project-daily-logs/generate', {'project_id': pid, 'log_date': '2026-12-02', 'period_type': period_type})
                draft['period_type'] = period_type
                log = server.api('POST', '/api/project-daily-logs', draft, 201)
                assert log['period_type'] == period_type
            server.api('POST', '/api/worklogs', {'project_id': pid, 'period_type': 'month', 'log_date': '2026-12-01', 'content': '旧入口个人报告也纳入项目明细'}, 201)
            all_reports = server.api('GET', f'/api/projects/{pid}/work-ledger?date_from=2026-12-01&date_to=2026-12-31')
            assert all_reports['total'] == 4 and any(r['source'] == 'personal' for r in all_reports['items'])
            filters = urllib.parse.urlencode({'date_from': '2026-12-01', 'date_to': '2026-12-31', 'member_id': member['id']})
            ledger = server.api('GET', f'/api/projects/{pid}/work-ledger?{filters}&limit=1')
            assert ledger['total'] == 3 and len(ledger['items']) == 1
            raw = server.download(f'/api/projects/{pid}/work-ledger/export?{filters}&limit=1')
            rows = list(csv.reader(io.StringIO(raw.decode('utf-8-sig'))))
            assert len(rows) == 4 and any('保留换行' in r[6] for r in rows[1:])
            attachment = server.upload_png(png())
            a = server.api('POST', '/api/records', {'content': '共用图片A', 'attachments': [attachment]}, 201)
            b = server.api('POST', '/api/records', {'content': '共用图片B', 'attachments': [attachment]}, 201)
            for record in (a, b):
                server.api('DELETE', f'/api/records/{record["id"]}', {'version': record['version']})
                trashed = next(r for r in server.api('GET', '/api/trash?kind=records')['items'] if r['id'] == record['id'])
                server.api('POST', f'/api/trash/records/{record["id"]}/purge', {'version': trashed['version'], 'confirmation': '永久删除'})
                exists = (root / 'attachments' / attachment['id']).exists()
                assert exists == (record is a)
            for i in range(34):
                server.api('POST', '/api/records', {'content': f'连续时间线 {i}'}, 201)
            first = server.api('GET', '/api/records?limit=30')
            second = server.api('GET', '/api/records?' + urllib.parse.urlencode({'limit': 30, 'cursor': first['next_cursor']}))
            assert len(first['items']) == 30 and len(second['items']) == 4
            assert not ({r['id'] for r in first['items']} & {r['id'] for r in second['items']})
            assert server.api('GET', '/api/audit/verify')['ok']
            backup = server.api('POST', '/api/backups', {}, 201)
            server.stop()
            with sqlite3.connect(root / 'app.db') as db:
                assert db.execute('PRAGMA user_version').fetchone()[0] == 11
                assert db.execute('SELECT count(*) FROM purge_permissions').fetchone()[0] == 0
            server.cli('--verify-backup', root / 'backups' / backup['name'])
            target = Path(tmp) / 'restored'
            recovery = BinaryServer(binary, target, port())
            recovery.cli('--restore', root / 'backups' / backup['name'])
            try:
                recovery.start()
                assert recovery.api('GET', f'/api/projects/{pid}/work-ledger?{filters}')['total'] == 3
                assert recovery.api('GET', '/api/records?limit=1')['total'] == 34
                assert recovery.api('GET', '/api/audit/verify')['ok']
                recovery.stop()
            finally:
                recovery.cleanup()
            print('PASS: actual binary shared identities, day/week/month reports, complete multiline CSV, 34-row cursor timeline, shared-image purge, backup independent restore' + (', schema10 upgrade/protection backup with unchanged historical report' if old else ''))
        finally:
            server.cleanup()


if __name__ == '__main__':
    main()
