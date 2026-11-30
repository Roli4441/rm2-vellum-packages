"""A tiny stand-in for the Logiscool servers, made-up data only.

python dev/mock_logiscool.py [port]   (default 8977)

Serves what the app calls: /env-config.js, /calendar.ics, the OAuth steps
(/api/login sets a cookie, /api/oauth/authorize redirects with ?code= only when
that cookie comes back, /api/oauth/token) and the Scoolcode API the tananyag
tab reads. Login: teszt / kamu. GET /expire makes the current token invalid.
"""

import json
import sys
from datetime import date, timedelta
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8977
BASE = f"http://127.0.0.1:{PORT}"
state = {"token": "tok-1", "valid": True}


def ics():
    d = date.today() + timedelta(days=1)
    return "\r\n".join([
        "BEGIN:VCALENDAR", "BEGIN:VEVENT",
        "SUMMARY:W930TESZT #3 Teszt Tanár",
        f"DTSTART:{d:%Y%m%d}T093000Z", f"DTEND:{d:%Y%m%d}T110000Z",
        "LOCATION:Terem1",
        "DESCRIPTION:Subject: digital.intelligence.112\\nLesson: 2\\nTrainers: Teszt Tanár",
        "X-EVENTDATA-COURSETYPE_ID:crmct1", "X-EVENTDATA-SUBJECT_ID:crmsub1", "X-EVENTDATA-TRAINERS_FULLNAME:Teszt Tanár",
        "END:VEVENT", "END:VCALENDAR", ""])


TIMESHEET = {"content": {"entries": [
    {"type": "group", "duration": 10, "content": {"topic": "Ráhangolódás", "entries": [
        {"type": "text", "content": "<p>Kérdezd meg, <b>mi volt a héten</b>.</p>"}]}},
    {"type": "group", "duration": 30, "content": {"topic": "Ciklusok", "entries": [
        {"type": "code", "content": {"details": "<p>Mutasd meg:</p>", "code": "for i in range(3):\n    print(i)"}}]}},
]}}


class H(BaseHTTPRequestHandler):
    def send(self, code, body, ctype="application/json", headers=()):
        data = body if isinstance(body, bytes) else (body if isinstance(body, str) else json.dumps(body)).encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        for k, v in headers:
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        if self.path == "/api/login":
            if body.get("username") == "teszt" and body.get("password") == "kamu":
                return self.send(200, {"success": True}, headers=[("Set-Cookie", "sid=ok; Path=/; HttpOnly")])
            return self.send(200, {"success": False, "error": "invalid_credentials"})
        if self.path == "/api/oauth/token":
            if body.get("code") == "CODE1" and body.get("client_secret") == "sekret":
                state["token"] = "tok-" + str(int(state["token"].split("-")[1]) + 1)
                state["valid"] = True
                return self.send(200, {"access_token": state["token"]})
            return self.send(400, {"error": "invalid_grant"})
        self.send(404, {})

    def do_GET(self):
        u = urlparse(self.path)
        q = parse_qs(u.query)
        if u.path == "/env-config.js":
            return self.send(200, "window._env_ = {\n"
                             f'  REACT_APP_API_URL: "{BASE}/api",\n  REACT_APP_OAUTH_URL: "{BASE}",\n'
                             '  REACT_APP_CLIENT_ID: "universe-profile",\n  REACT_APP_CLIENT_SECRET: "sekret",\n}', "text/javascript")
        if u.path == "/calendar.ics":
            return self.send(200, ics(), "text/calendar")
        if u.path == "/expire":
            state["valid"] = False
            return self.send(200, {"expired": True})
        if u.path == "/api/oauth/authorize":
            ok = "sid=ok" in (self.headers.get("Cookie") or "")
            return self.send(307, b"", headers=[("Location", f"{BASE}/auth/scoolcode?code=CODE1" if ok else "/login")])
        if u.path in ("/auth/scoolcode", "/login"):
            return self.send(200, "<html>page</html>", "text/html")
        if u.path.startswith("/api/"):
            if not state["valid"] or q.get("access_token", [""])[0] != state["token"]:
                return self.send(401, {"message": "Unauthorized"})
            path = u.path[4:]
            # Like the real one for a trainer: no curricula, CRM subjects without course types.
            if path == "/crm-curricula/tree":
                return self.send(200, {"curricula": [], "subjects": [
                    {"id": "crmsub1", "key": "digital.intelligence.112", "name": "Digitális Intelligencia", "courseTypes": []},
                    {"id": "crmsub2", "key": "digital.intelligence.111", "name": "Digitális Intelligencia", "courseTypes": []}]})
            if path == "/curricula":
                return self.send(200, [{"id": "c1", "name": "Digital Intelligence"}])
            if path == "/subjects":
                return self.send(200, [{"id": "s1", "name": "DI", "curriculum": "c1"}])
            if path == "/course-types":
                return self.send(200, [{"id": "ct1", "name": "112 - Digital Intelligence", "subject": "s1", "language": "en", "version": 2026.2},
                                       {"id": "ct0", "name": "Open day for Digital Intelligence 112", "subject": "s1", "language": "en", "version": 2026.2}])
            if path == "/course-types/ct1/lessons":
                return self.send(200, [{"id": f"l{i}", "lessonIndex": i, "summary": f"Teszt óra {i}", "description": "leírás",
                                        "timesheet": f"ts{i}", "published": True} for i in range(1, 4)])
            if path.startswith("/course-types/ct1/lessons/"):
                return self.send(500, {"message": "the real API wants the lesson id here"})
            if path.startswith("/course-types/crm"):
                return self.send(403, {"message": "Forbidden"})
            if path.startswith("/files/ts") and path.endswith("/data"):
                return self.send(200, TIMESHEET)
        self.send(404, {})

    def log_message(self, fmt, *args):
        sys.stderr.write("mock: " + fmt % args + "\n")


print(f"mock Logiscool on {BASE}", flush=True)
ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
