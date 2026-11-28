"""Minimal stand-in for a monitoring server, used by the package smoke test."""

import json
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, HTTPServer

TOKEN = "smoke-token"
CREDENTIAL = "smoke-credential"


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        bearer = self.headers.get("Authorization", "")

        if self.path == "/api/agent/v1/register" and bearer == f"Bearer {TOKEN}":
            self.reply({"host_id": "smoke-host", "credential": CREDENTIAL})
            print("register", flush=True)
        elif self.path == "/api/agent/v1/heartbeat" and bearer == f"Bearer {CREDENTIAL}":
            self.reply({"server_time": datetime.now(timezone.utc).isoformat(), "config_version": 1})
            print("heartbeat", flush=True)
        else:
            self.send_error(401)

    def reply(self, body):
        data = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *args):
        pass


HTTPServer(("127.0.0.1", 9099), Handler).serve_forever()
