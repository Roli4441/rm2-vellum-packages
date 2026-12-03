"""Read-only Gmail inbox feed for the reMarkable mail app.

Two kinds of account:
  * IMAP accounts (MAIL_ACCOUNTS): read here, read-only, with BODY.PEEK, so
    nothing is marked as read.
  * Pushed accounts: an Apps Script in a mailbox that cannot use IMAP (e.g. a
    school Workspace account) POSTs its recent messages here. The push path
    has its own token and can only write, never read.

Routes:
  GET  /<secret>/inbox             -> recent messages of every account, newest first
  GET  /<secret>/msg/<acct>/<uid>  -> one message as plain text
  POST /push/<push token>/<name>   -> replace the snapshot of pushed account <name>

Env:
  MAIL_SECRET      >= 24 chars, required (read access)
  MAIL_PUSH_TOKEN  >= 24 chars, enables the push route
  MAIL_ACCOUNTS    "user1@gmail.com:app password,user2@gmail.com:app password"
  MAIL_LIMIT       messages per account in the list (default 30)
  MAIL_CACHE_S     seconds the IMAP list is cached (default 60)
  MAIL_STALE_S     warn when a pushed account is older than this (default 1800)
  STATE_DIRECTORY  where pushed snapshots survive restarts (set by systemd)
  HOST / PORT      default 127.0.0.1 / 8789
"""

import email
import email.policy
import email.utils
import hmac
import imaplib
import json
import os
import pathlib
import re
import threading
import time
from html.parser import HTMLParser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

IMAP_HOST = "imap.gmail.com"
MAX_BODY_CHARS = 30000
MAX_PUSH_BYTES = 8 * 1024 * 1024
PUSH_NAME = re.compile(r"[a-z][a-z0-9_-]{0,31}")

SECRET = os.environ.get("MAIL_SECRET", "")
PUSH_TOKEN = os.environ.get("MAIL_PUSH_TOKEN", "")
LIMIT = int(os.environ.get("MAIL_LIMIT", "30"))
CACHE_S = int(os.environ.get("MAIL_CACHE_S", "60"))
STALE_S = int(os.environ.get("MAIL_STALE_S", "1800"))
STATE_DIR = pathlib.Path(os.environ["STATE_DIRECTORY"]) if os.environ.get("STATE_DIRECTORY") else None


def parse_accounts(raw):
    accounts = []
    for item in filter(None, (s.strip() for s in raw.split(","))):
        user, sep, password = item.partition(":")
        if not sep or not user or not password:
            # The entry itself is never printed: without the colon it holds the password.
            raise SystemExit("MAIL_ACCOUNTS entry must be user:password")
        accounts.append((user.strip(), password.strip()))
    return accounts


ACCOUNTS = parse_accounts(os.environ.get("MAIL_ACCOUNTS", ""))

_cache = {"at": 0.0, "data": None}
_cache_lock = threading.Lock()
# account index -> its last good list, served (with the error) while IMAP fails
_last_good = {}

# name -> {"accountName", "received", "messages": [full message dicts]}
_pushed = {}
_pushed_lock = threading.Lock()


def describe(exc):
    arg = exc.args[0] if exc.args else exc
    return arg.decode(errors="replace") if isinstance(arg, bytes) else str(arg)


def header(msg, name):
    """A header as text. Never raises: one badly encoded header must not break the list."""
    try:
        value = msg.get(name)
    except Exception:  # the email package raises many kinds of errors on broken headers
        return ""
    return str(value).strip() if value is not None else ""


def header_date(msg):
    try:
        return int(email.utils.parsedate_to_datetime(header(msg, "Date")).timestamp())
    except (TypeError, ValueError, IndexError, OverflowError):
        return 0


# ---------------------------------------------------------------- IMAP accounts

def open_inbox(user, password):
    conn = imaplib.IMAP4_SSL(IMAP_HOST, timeout=30)
    conn.login(user, password)
    conn.select("INBOX", readonly=True)
    return conn


def list_account(index, user, password):
    conn = open_inbox(user, password)
    try:
        _, data = conn.uid("SEARCH", None, "ALL")
        uids = data[0].split()[-LIMIT:]
        if not uids:
            return []
        _, rows = conn.uid(
            "FETCH",
            b",".join(uids),
            "(UID FLAGS BODY.PEEK[HEADER.FIELDS (FROM SUBJECT DATE)])",
        )
    finally:
        conn.logout()

    messages = []
    for i, row in enumerate(rows):
        if not isinstance(row, tuple):
            continue
        # FLAGS can come before or after the header literal, so look at both parts.
        tail = rows[i + 1] if i + 1 < len(rows) and isinstance(rows[i + 1], bytes) else b""
        meta = (row[0] + b" " + tail).decode(errors="replace")
        uid = re.search(r"UID (\d+)", meta)
        if not uid:
            continue
        hdr = email.message_from_bytes(row[1], policy=email.policy.default)
        name, addr = email.utils.parseaddr(header(hdr, "From"))
        messages.append({
            "account": str(index),
            "accountName": user,
            "uid": uid.group(1),
            "from": name or addr or "(ismeretlen feladó)",
            "subject": header(hdr, "Subject") or "(nincs tárgy)",
            "date": header_date(hdr),
            "unread": "\\Seen" not in meta,
        })
    return messages


def imap_inbox():
    with _cache_lock:
        if _cache["data"] is not None and time.time() - _cache["at"] < CACHE_S:
            return _cache["data"]
        messages, errors = [], []
        for i, (user, password) in enumerate(ACCOUNTS):
            try:
                _last_good[i] = list_account(i, user, password)
            except Exception as exc:  # one broken account must not hide the others
                errors.append(f"{user}: {describe(exc)}")
            messages += _last_good.get(i, [])
        data = (messages, errors)
        if not errors:
            _cache.update(at=time.time(), data=data)
        return data


class _TextExtractor(HTMLParser):
    BLOCK = {"p", "div", "br", "tr", "li", "h1", "h2", "h3", "h4", "table", "blockquote"}

    def __init__(self):
        super().__init__()
        self.parts, self._skip = [], 0

    def handle_starttag(self, tag, attrs):
        if tag in ("style", "script", "head"):
            self._skip += 1
        elif tag in self.BLOCK:
            self.parts.append("\n")

    def handle_endtag(self, tag):
        if tag in ("style", "script", "head") and self._skip:
            self._skip -= 1
        elif tag in self.BLOCK:
            self.parts.append("\n")

    def handle_data(self, data):
        if not self._skip:
            self.parts.append(data)


def html_to_text(markup):
    parser = _TextExtractor()
    parser.feed(markup)
    parser.close()
    text = "".join(parser.parts)  # HTMLParser has already turned &amp; and friends into text
    text = re.sub(r"[ \t\xa0]+", " ", text)
    return re.sub(r"\n\s*\n\s*\n+", "\n\n", text).strip()


def part_text(part):
    try:
        return part.get_content()
    except (LookupError, ValueError, AssertionError):  # unknown or lying charset
        payload = part.get_payload(decode=True) or b""
        return payload.decode("utf-8", errors="replace")


def body_text(msg):
    try:
        plain = msg.get_body(preferencelist=("plain",))
        rich = msg.get_body(preferencelist=("html",))
    except Exception:
        plain = rich = None
    if plain is not None:
        text = part_text(plain).strip()
        if text or rich is None:  # an empty plain part next to HTML: the HTML is the mail
            return text
    if rich is not None:
        return html_to_text(part_text(rich))
    return ""


def imap_message(index, uid):
    user, password = ACCOUNTS[index]
    conn = open_inbox(user, password)
    try:
        _, rows = conn.uid("FETCH", uid, "(BODY.PEEK[])")
    finally:
        conn.logout()
    raw = next((r[1] for r in rows if isinstance(r, tuple)), None)
    if raw is None:
        return None
    msg = email.message_from_bytes(raw, policy=email.policy.default)
    name, addr = email.utils.parseaddr(header(msg, "From"))
    try:
        attachments = [p.get_filename() for p in msg.iter_attachments() if p.get_filename()]
    except Exception:
        attachments = []
    return {
        "account": str(index),
        "accountName": user,
        "uid": uid,
        "from": f"{name} <{addr}>" if name else addr,
        "to": header(msg, "To"),
        "subject": header(msg, "Subject") or "(nincs tárgy)",
        "date": header(msg, "Date"),
        "ts": header_date(msg),  # the tablet shows this in its own time zone
        "body": body_text(msg)[:MAX_BODY_CHARS],
        "attachments": attachments,
    }


# -------------------------------------------------------------- pushed accounts

def _text(value, limit):
    return value[:limit] if isinstance(value, str) else ""


def clean_push(name, payload):
    """Validate a snapshot from the Apps Script; raises ValueError."""
    if not isinstance(payload, dict) or not isinstance(payload.get("messages"), list):
        raise ValueError("body must be {accountName, messages: [...]}")
    account_name = _text(payload.get("accountName"), 200) or name
    messages = []
    for m in payload["messages"][:LIMIT]:
        if not isinstance(m, dict) or not _text(m.get("uid"), 100):
            raise ValueError("every message needs a string uid")
        date = m.get("date")
        sender = _text(m.get("from"), 500)
        name_part, addr = email.utils.parseaddr(sender)
        messages.append({
            "account": name,
            "accountName": account_name,
            "uid": m["uid"][:100],
            "from": name_part or addr or sender,
            "fromFull": sender,
            "to": _text(m.get("to"), 2000),
            "subject": _text(m.get("subject"), 1000) or "(nincs tárgy)",
            "date": int(date) if isinstance(date, (int, float)) and abs(date) < 1e11 else 0,
            "unread": bool(m.get("unread")),
            "body": _text(m.get("body"), MAX_BODY_CHARS),
            "attachments": [a[:300] for a in (m.get("attachments") if isinstance(m.get("attachments"), list) else [])
                            if isinstance(a, str)][:50],
        })
    return {"accountName": account_name, "received": int(time.time()), "messages": messages}


def store_push(name, snapshot):
    with _pushed_lock:
        _pushed[name] = snapshot
    if STATE_DIR:
        tmp = STATE_DIR / f"{name}.json.tmp"
        tmp.write_text(json.dumps(snapshot, ensure_ascii=False), encoding="utf-8")
        tmp.replace(STATE_DIR / f"{name}.json")


def load_pushed():
    if not STATE_DIR:
        return
    for path in STATE_DIR.glob("*.json"):
        if PUSH_NAME.fullmatch(path.stem):
            _pushed[path.stem] = json.loads(path.read_text(encoding="utf-8"))


def pushed_inbox():
    """Messages, and the pushed accounts that stopped arriving: [{accountName, received}]."""
    messages, stale = [], []
    with _pushed_lock:
        snapshots = list(_pushed.values())
    for snap in snapshots:
        messages += [{k: m[k] for k in ("account", "accountName", "uid", "from", "subject", "date", "unread")}
                     for m in snap["messages"]]
        if time.time() - snap["received"] > STALE_S:
            stale.append({"accountName": snap["accountName"], "received": snap["received"]})
    return messages, stale


def pushed_message(name, uid):
    with _pushed_lock:
        snap = _pushed.get(name)
    if not snap:
        return None
    m = next((m for m in snap["messages"] if m["uid"] == uid), None)
    if m is None:
        return None
    # "date" is text for an older app; the current one formats "ts" in the tablet's zone.
    date = time.strftime("%Y.%m.%d. %H:%M", time.localtime(m["date"])) if m["date"] else ""
    return {**m, "from": m["fromFull"], "date": date, "ts": m["date"]}


# ----------------------------------------------------------------------- HTTP

def inbox():
    imap_messages, imap_errors = imap_inbox()
    push_messages, stale = pushed_inbox()
    messages = sorted(imap_messages + push_messages, key=lambda m: m["date"], reverse=True)
    return {"messages": messages, "errors": imap_errors, "stale": stale, "fetched": int(time.time())}


def matches(given, expected):
    return bool(expected) and hmac.compare_digest(given.encode(), expected.encode())


class Handler(BaseHTTPRequestHandler):
    def parts(self):
        # No path yet when the request line itself was malformed.
        return getattr(self, "path", "").split("?")[0].strip("/").split("/")

    def do_GET(self):
        parts = self.parts()
        if not matches(parts[0], SECRET):
            return self.send_json(404, {"error": "not found"})
        route = parts[1:]
        try:
            if route == ["inbox"]:
                return self.send_json(200, inbox())
            if len(route) == 3 and route[0] == "msg":
                acct, uid = route[1], route[2]
                if acct.isdigit() and uid.isdigit() and int(acct) < len(ACCOUNTS):
                    result = imap_message(int(acct), uid)
                elif PUSH_NAME.fullmatch(acct):
                    result = pushed_message(acct, uid)
                else:
                    result = None
                if result is None:
                    return self.send_json(404, {"error": "message not found"})
                return self.send_json(200, result)
        except (imaplib.IMAP4.error, OSError) as exc:
            return self.send_json(502, {"error": f"IMAP: {describe(exc)}"})
        except Exception as exc:
            # Without this the connection just closes and the tablet only sees "HTTP 0".
            print(f"GET {'/'.join(route)} failed: {exc!r}", flush=True)
            return self.send_json(500, {"error": f"szerverhiba: {describe(exc)}"})
        return self.send_json(404, {"error": "not found"})

    def do_POST(self):
        parts = self.parts()
        if len(parts) != 3 or parts[0] != "push" or not matches(parts[1], PUSH_TOKEN) \
                or not PUSH_NAME.fullmatch(parts[2]):
            return self.send_json(404, {"error": "not found"})
        length = int(self.headers.get("Content-Length") or 0)
        if not 0 < length <= MAX_PUSH_BYTES:
            return self.send_json(413, {"error": "body missing or too large"})
        try:
            snapshot = clean_push(parts[2], json.loads(self.rfile.read(length)))
        except (ValueError, TypeError, OverflowError) as exc:
            return self.send_json(400, {"error": str(exc)})
        store_push(parts[2], snapshot)
        return self.send_json(200, {"stored": len(snapshot["messages"])})

    def send_json(self, status, payload):
        body = json.dumps(payload, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        # Log the route without the secret / push token.
        parts = self.parts()
        route = ["push"] + parts[2:] if parts[0] == "push" else parts[1:]
        code = args[1] if len(args) > 1 else ""
        print(f"{self.command} {'/'.join(route) or '-'} {code}", flush=True)


def main():
    if len(SECRET) < 24:
        raise SystemExit("MAIL_SECRET must be at least 24 characters")
    if PUSH_TOKEN and len(PUSH_TOKEN) < 24:
        raise SystemExit("MAIL_PUSH_TOKEN must be at least 24 characters")
    if not ACCOUNTS and not PUSH_TOKEN:
        raise SystemExit("set MAIL_ACCOUNTS and/or MAIL_PUSH_TOKEN")
    load_pushed()
    host = os.environ.get("HOST", "127.0.0.1")
    port = int(os.environ.get("PORT", "8789"))
    print(f"rm-mail on {host}:{port}, {len(ACCOUNTS)} IMAP account(s), "
          f"{len(_pushed)} pushed account(s)", flush=True)
    ThreadingHTTPServer((host, port), Handler).serve_forever()


if __name__ == "__main__":
    main()
