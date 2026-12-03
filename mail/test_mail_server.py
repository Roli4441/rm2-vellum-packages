"""python3 -m unittest test_mail_server  (no network, a fake IMAP connection)"""

import json
import os
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from unittest import mock

os.environ.setdefault("MAIL_SECRET", "s" * 24)
os.environ.setdefault("MAIL_ACCOUNTS", "a@gmail.com:pw")
import mail_server as ms  # noqa: E402

HEADERS = [
    # 8-bit UTF-8 straight in the header, common in Hungarian mail
    (b"1 (UID 11 FLAGS (\\Seen) BODY[HEADER.FIELDS (FROM SUBJECT DATE)] {99}",
     b"From: J\xc3\xa1nos <j@x.hu>\r\nSubject: \xc3\xa1rv\xc3\xadzt\xc5\xb1r\xc5\x91\r\n"
     b"Date: Sun, 29 Nov 2026 10:00:00 +0100\r\n\r\n", b")"),
    # unknown charset used to raise LookupError and kill the whole list
    (b"2 (UID 12 FLAGS () BODY[HEADER.FIELDS (FROM SUBJECT DATE)] {99}",
     b"From: =?x-bogus?Q?Bob?= <b@x.hu>\r\nSubject: =?x-bogus?B?SGVsbG8=?=\r\nDate: garbage\r\n\r\n", b")"),
    # broken base64 used to raise HeaderParseError; FLAGS after the literal
    (b"3 (UID 13 BODY[HEADER.FIELDS (FROM SUBJECT DATE)] {99}",
     b"From: c@x.hu\r\nSubject: =?utf-8?B?broken*?=\r\nDate: Mon, 30 Nov 2026 09:00:00 +0100\r\n\r\n",
     b" FLAGS (\\Seen))"),
]

FULL = (b"From: =?UTF-8?Q?Kov=C3=A1cs?= <k@x.hu>\r\nTo: a@gmail.com\r\nSubject: Hi\r\n"
        b"Date: Mon, 30 Nov 2026 09:00:00 +0100\r\nContent-Type: text/plain; charset=x-bogus\r\n\r\nSzia!\r\n")


class FakeConn:
    def uid(self, cmd, *args):
        if cmd == "SEARCH":
            return "OK", [b"11 12 13"]
        if "BODY.PEEK[]" in args[-1]:
            return "OK", [(b"1 (UID 13 BODY[] {99}", FULL), b")"]
        rows = []
        for meta, literal, tail in HEADERS:
            rows += [(meta, literal), tail]
        return "OK", rows

    def logout(self):
        pass


class Test(unittest.TestCase):
    def setUp(self):
        ms._cache.update(at=0.0, data=None)
        ms._last_good.clear()
        patcher = mock.patch.object(ms, "open_inbox", lambda u, p: FakeConn())
        patcher.start()
        self.addCleanup(patcher.stop)

    def test_list_survives_broken_headers(self):
        msgs = {m["uid"]: m for m in ms.list_account(0, "a@gmail.com", "pw")}
        self.assertEqual(set(msgs), {"11", "12", "13"})
        self.assertEqual(msgs["11"]["from"], "János")
        self.assertEqual(msgs["11"]["subject"], "árvíztűrő")
        self.assertFalse(msgs["11"]["unread"])
        self.assertTrue(msgs["12"]["unread"])
        self.assertEqual(msgs["12"]["date"], 0)
        self.assertFalse(msgs["13"]["unread"], "FLAGS after the literal")

    def test_message_with_unknown_charset(self):
        m = ms.imap_message(0, "13")
        self.assertEqual(m["body"], "Szia!")
        self.assertEqual(m["from"], "Kovács <k@x.hu>")

    def test_http(self):
        server = ThreadingHTTPServer(("127.0.0.1", 0), ms.Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.shutdown)
        base = f"http://127.0.0.1:{server.server_port}/{ms.SECRET}"
        data = json.load(urllib.request.urlopen(base + "/inbox"))
        self.assertEqual([m["uid"] for m in data["messages"]], ["13", "11", "12"])
        self.assertEqual(data["errors"], [])
        # an unexpected crash is a JSON error, not a dropped connection
        with mock.patch.object(ms, "inbox", side_effect=RuntimeError("boom")):
            with self.assertRaises(urllib.error.HTTPError) as cm:
                urllib.request.urlopen(base + "/inbox")
        self.assertEqual(cm.exception.code, 500)
        self.assertIn("boom", json.load(cm.exception)["error"])

    def test_failed_imap_keeps_the_last_list(self):
        self.assertEqual(len(ms.imap_inbox()[0]), 3)
        ms._cache.update(at=0.0, data=None)
        with mock.patch.object(ms, "open_inbox", side_effect=OSError("no route")):
            messages, errors = ms.imap_inbox()
        self.assertEqual(len(messages), 3)
        self.assertEqual(errors, ["a@gmail.com: no route"])

    def test_body(self):
        def parse(raw):
            return ms.email.message_from_bytes(raw, policy=ms.email.policy.default)
        alt = (b"Content-Type: multipart/alternative; boundary=b\r\n\r\n"
               b"--b\r\nContent-Type: text/plain\r\n\r\n \r\n"
               b"--b\r\nContent-Type: text/html\r\n\r\n<p>Szia</p>\r\n--b--\r\n")
        self.assertEqual(ms.body_text(parse(alt)), "Szia", "empty plain part falls back to HTML")
        # entities are decoded once: an escaped tag stays visible text
        self.assertEqual(ms.html_to_text("<p>a &amp;lt;b&amp;gt; &amp; c</p>"), "a &lt;b&gt; & c")

    def test_account_error_never_shows_the_entry(self):
        with self.assertRaises(SystemExit) as cm:
            ms.parse_accounts("user@gmail.com abcd efgh")
        self.assertNotIn("abcd", str(cm.exception))
        self.assertNotIn("gmail", str(cm.exception))

    def test_push(self):
        snap = ms.clean_push("suli", {"messages": [
            {"uid": "1", "from": "T <t@x.hu>", "date": float("inf"), "attachments": 5, "body": "x"}]})
        self.assertEqual(snap["messages"][0]["date"], 0)
        self.assertEqual(snap["messages"][0]["attachments"], [])
        with mock.patch.dict(ms._pushed, {"suli": {**snap, "received": 1}}, clear=True):
            messages, stale = ms.pushed_inbox()
            self.assertEqual(stale, [{"accountName": "suli", "received": 1}])
            self.assertEqual(ms.pushed_message("suli", "1")["ts"], 0)
            self.assertEqual(ms.inbox()["stale"], stale)

    def test_message_has_epoch(self):
        self.assertEqual(ms.imap_message(0, "13")["ts"], 1796025600)


if __name__ == "__main__":
    unittest.main()
