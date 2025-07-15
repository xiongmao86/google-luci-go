#!/usr/bin/env python3
import json
import sqlite3

con = sqlite3.connect(":memory:")
cur = con.cursor()

def run_user_command(payload):
    if not isinstance(payload, list):
        return "bad payload"
    if payload[0] == "execute":
        assert len(payload) == 2
        con.execute(payload[1])
    if payload[0] == "fetchone":
        return cur.fetchone()
    if payload[0] == "commit":
        return cur.

for line in sys.stdin:
    if not line:
        continue
    payload = json.loads(line)
    if not isinstance(payload, list):
        json.dump()

