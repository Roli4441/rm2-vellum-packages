#!/usr/bin/env python3
"""Mini fake KRÉTA for the tablet app: only the calls it makes, invented data.

Listens on 127.0.0.1:8765. The login works like KRÉTA's IdentityServer: the
authorize call lands on a form with an antiforgery token, the form takes the
school, username and password below, and the redirect carries a PKCE code. The
refresh token rotates on every use, so a client that keeps an old one fails
with invalid_grant, as the real login may.
"""
import base64
import hashlib
import json
import secrets
from datetime import date, datetime, time, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from html import escape
from http.cookies import SimpleCookie
from urllib.parse import parse_qs, quote, urlencode, urlparse
from zoneinfo import ZoneInfo

HOST, PORT = "127.0.0.1", 8765
ZONE = ZoneInfo("Europe/Budapest")
SUBJECTS = ["Matematika", "Irodalom", "Biológia", "Földrajz", "Kémia"]
TEACHERS = ["Próba Anna", "Teszt Béla", "Minta Cecília", "Példa Dénes", "Kitalált Edit"]
SLOTS = [(8, 0), (8, 55), (9, 50), (10, 45), (11, 40)]
LATE_SLOTS = [(12, 35), (13, 30), (14, 25), (15, 20)]
tokens = {"current": "mini-start"}
LOGIN = {"InstituteCode": "teszt", "UserName": "diak", "Password": "kamu"}
sessions = set()
codes = {}  # code -> PKCE challenge


def utc(day, hour=0, minute=0):
    local = datetime.combine(day, time(hour, minute), ZONE)
    return local.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def monday_of(day):
    return day - timedelta(days=day.weekday())


def day_param(query, name, default):
    return date.fromisoformat(query.get(name, [default.isoformat()])[0][:10])


def subject(index):
    return {"Nev": SUBJECTS[index % len(SUBJECTS)]}


def lessons(query):
    start = day_param(query, "datumTol", monday_of(date.today()))
    out = []
    for offset in range(5):
        day = start + timedelta(days=offset)
        # Tuesday is a long day, to see nine rows fit.
        for slot, (hour, minute) in enumerate(SLOTS + LATE_SLOTS if offset == 1 else SLOTS):
            index = offset + slot
            end = datetime.combine(day, time(hour, minute)) + timedelta(minutes=45)
            state = "Elmaradt" if (offset, slot) == (2, 4) else "Naplozott"
            given = "hw-1" if (offset, slot) == (0, 0) else None
            out.append({
                "Tema": f"Kitalált óra témája {slot + 1}", "OsztalyCsoport": {"Nev": "9.A"},
                "HaziFeladatUid": given, "BejelentettSzamonkeresUid": None,
                "KezdetIdopont": utc(day, hour, minute), "VegIdopont": utc(day, end.hour, end.minute),
                "Oraszam": slot + 1, "TeremNeve": str(101 + slot), "TanarNeve": TEACHERS[index % 5],
                "HelyettesTanarNeve": TEACHERS[0] if (offset, slot) == (1, 2) else None,
                "Allapot": {"Nev": state}, "Tantargy": subject(index), "Nev": SUBJECTS[index % 5],
            })
    return out


WORDS = {5: "Jeles", 4: "Jó", 3: "Közepes", 2: "Elégséges", 1: "Elégtelen"}
MODES = ["Írásbeli témazáró dolgozat", "Szóbeli felelet", "Írásbeli röpdolgozat", "Házi feladat"]


def grades():
    values = [5, 4, 3, 5, 2, 4, 5, 3, 4, 5, 1, 4, 5, 3, 4, 4, 5, 2, 3, 5]
    out = [{
        "KeszitesDatuma": utc(date.today() - timedelta(days=index * 3)),
        "RogzitesDatuma": utc(date.today() - timedelta(days=index * 3 - 1), 15, 20), "SzamErtek": value,
        "SzovegesErtek": f"{WORDS[value]}({value})", "SzovegesErtekelesRovidNev": None,
        "SulySzazalekErteke": 200 if index % 4 == 0 else 100, "Tema": f"Kitalált téma {index + 1}",
        "ErtekeloTanarNeve": TEACHERS[index % 5], "Mod": {"Leiras": MODES[index % 4]},
        "Tipus": {"Nev": "evkozi_jegy_ertekeles", "Leiras": "Évközi jegy/értékelés"},
        "ErtekFajta": {"Nev": "Osztalyzat"}, "Tantargy": subject(index),
    } for index, value in enumerate(values)]
    out.append({
        "KeszitesDatuma": utc(date.today() - timedelta(days=60)), "RogzitesDatuma": utc(date.today() - timedelta(days=60)),
        "SzamErtek": 4, "SzovegesErtek": "Jó(4)", "SulySzazalekErteke": 100, "Tema": None,
        "ErtekeloTanarNeve": TEACHERS[0], "Mod": None,
        "Tipus": {"Nev": "felevi_jegy_ertekeles", "Leiras": "Félévi jegy/értékelés"},
        "ErtekFajta": {"Nev": "Osztalyzat"}, "Tantargy": subject(0),
    })
    return out


def homework():
    return [{"Uid": f"hw-{index}", "HataridoDatuma": utc(date.today() + timedelta(days=days)), "Szoveg": text,
             "Tantargy": subject(index)}
            for index, (days, text) in enumerate([(1, "<p>Oldd meg a kitalált példákat.</p>"), (3, "Olvasd el a kitalált novellát.")])]


def exams():
    return [{"Uid": "ex-0", "Datum": utc(date.today() + timedelta(days=4)), "OrarendiOraOraszama": 2,
             "Modja": {"Leiras": "Írásbeli röpdolgozat"}, "Temaja": "Kitalált témazáró", "Tantargy": subject(2)}]


def weeks(query):
    start = monday_of(day_param(query, "orarendElemKezdoNapDatuma", date.today()))
    end = day_param(query, "orarendElemVegNapDatuma", start)
    out = []
    while start <= end:
        label = "A hét" if start.isocalendar().week % 2 else "B hét"
        out.append({"KezdoNapDatuma": utc(start), "Tipus": {"Leiras": label}})
        start += timedelta(days=7)
    return out


def school_year():
    out = []
    for offset in range(14, 23):  # a break, listed day by day
        out.append({"Datum": utc(date.today() + timedelta(days=offset)),
                    "Naptipus": {"Nev": "tanitasi_szunet", "Leiras": "Tanítási szünet"}})
    out.append({"Datum": utc(date.today() + timedelta(days=6)),
                "Naptipus": {"Nev": "tanitas_nelkuli_munkanap", "Leiras": "Tanítás nélküli munkanap"}})
    out.append({"Datum": utc(date.today() + timedelta(days=40)),
                "Naptipus": {"Nev": "elso_felev_vege", "Leiras": "Első félév vége"}})
    return out


def absences():
    states = ["Igazolt", "Igazolt", "Igazolando", "Igazolatlan", "Igazolt"]
    reasons = {"Igazolt": {"Leiras": "Orvosi igazolás"}, "Igazolando": None, "Igazolatlan": None}
    out = []
    for index, state in enumerate(states):
        day = date.today() - timedelta(days=4 + index * 9)
        for slot in range(1 if index % 2 else 3):
            out.append({
                "Datum": utc(day), "Ora": {"Oraszam": slot + 1}, "Tantargy": subject(index + slot),
                "Tipus": {"Nev": "hianyzas", "Leiras": "Hiányzás"}, "KesesPercben": None,
                "IgazolasAllapota": state, "IgazolasTipusa": reasons[state], "RogzitoTanarNeve": TEACHERS[slot],
            })
    out.append({
        "Datum": utc(date.today() - timedelta(days=2)), "Ora": {"Oraszam": 1}, "Tantargy": subject(1),
        "Tipus": {"Nev": "keses", "Leiras": "Késés"}, "KesesPercben": 7,
        "IgazolasAllapota": "Igazolatlan", "IgazolasTipusa": None, "RogzitoTanarNeve": TEACHERS[1],
    })
    return out


ROUTES = {
    "/ellenorzo/V3/Sajat/TanuloAdatlap": lambda q: {"Nev": "Teszt Diák", "IntezmenyNev": "Teszt Gimnázium"},
    "/ellenorzo/V3/Sajat/OrarendElemek": lessons,
    "/ellenorzo/V3/Sajat/Ertekelesek": lambda q: grades(),
    "/ellenorzo/V3/Sajat/HaziFeladatok": lambda q: homework(),
    "/ellenorzo/V3/Sajat/BejelentettSzamonkeresek": lambda q: exams(),
    "/ellenorzo/V3/Sajat/Intezmenyek/Hetirendek/Orarendi": weeks,
    "/ellenorzo/V3/Sajat/Mulasztasok": lambda q: absences(),
    "/ellenorzo/V3/Sajat/Intezmenyek/TanevRendje": lambda q: school_year(),
}


def b64(data):
    return base64.urlsafe_b64encode(json.dumps(data).encode()).rstrip(b"=").decode()


ACCESS = f'{b64({"alg": "none"})}.{b64({"role": "Tanulo", "kreta:institute_code": "teszt"})}.mini'


def issue():
    tokens["current"] = "mini-" + secrets.token_hex(8)
    return {"access_token": ACCESS, "refresh_token": tokens["current"], "expires_in": 1800}


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send_json(self, status, payload):
        data = json.dumps(payload, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def cookies(self):
        jar = SimpleCookie(self.headers.get("Cookie", ""))
        return {name: morsel.value for name, morsel in jar.items()}

    def redirect(self, target, cookie=None):
        self.send_response(302)
        self.send_header("Location", target)
        if cookie:
            self.send_header("Set-Cookie", cookie + "; Path=/; HttpOnly")
        self.send_header("Content-Length", "0")
        self.end_headers()

    def login_page(self, return_url, error=""):
        antiforgery = secrets.token_hex(8)
        hint = f"<p><b>{escape(error)}</b></p>" if error else "<p>Iskola: teszt, felhasználó: diak, jelszó: kamu</p>"
        page = (f"<!doctype html><meta charset=utf-8><h2>Mini kamu KRÉTA</h2>{hint}"
                f"<form method=post action='/Account/Login'>"
                f"<input type='hidden' name='ReturnUrl' value='{escape(return_url)}'>"
                f"<input name=\"__RequestVerificationToken\" type=\"hidden\" value=\"{antiforgery}\">"
                f"<input name=InstituteCode><input name=UserName><input name=Password type=password>"
                f"<button>Belépés</button></form>").encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Set-Cookie", f"af={antiforgery}; Path=/; HttpOnly")
        self.send_header("Content-Length", str(len(page)))
        self.end_headers()
        self.wfile.write(page)

    def do_GET(self):
        url = urlparse(self.path)
        query = parse_qs(url.query)
        if url.path == "/connect/authorize":
            return self.redirect("/Account/Login?" + urlencode({"ReturnUrl": "/connect/authorize/callback?" + url.query}))
        if url.path == "/Account/Login":
            return self.login_page(query.get("ReturnUrl", [""])[0])
        if url.path == "/connect/authorize/callback":
            if self.cookies().get("session") not in sessions:
                return self.redirect("/Account/Login?" + urlencode({"ReturnUrl": url.path + "?" + url.query}))
            code = secrets.token_hex(8)
            codes[code] = query["code_challenge"][0]
            return self.redirect(f'{query["redirect_uri"][0]}?code={code}&state={quote(query["state"][0])}')
        route = ROUTES.get(url.path)
        if route is None:
            return self.send_json(404, {"hiba": "nincs ilyen"})
        if self.headers.get("Authorization") != f"Bearer {ACCESS}":
            return self.send_json(401, {"hiba": "belépés kell"})
        self.send_json(200, route(query))

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        form = {key: values[0] for key, values in parse_qs(self.rfile.read(length).decode()).items()}
        path = urlparse(self.path).path
        if path == "/Account/Login":
            if not form.get("__RequestVerificationToken") or self.cookies().get("af") != form["__RequestVerificationToken"]:
                return self.send_json(400, {"hiba": "hiányzó antiforgery token"})
            if any(form.get(key) != value for key, value in LOGIN.items()):
                return self.login_page(form.get("ReturnUrl", ""), "Hibás felhasználónév vagy jelszó.")
            session = secrets.token_hex(8)
            sessions.add(session)
            return self.redirect(form.get("ReturnUrl", "/"), f"session={session}")
        if path == "/connect/revocation":
            if form.get("token") == tokens["current"]:
                tokens["current"] = "mini-revoked"
            return self.send_json(200, {})
        if path != "/connect/token":
            return self.send_json(404, {"hiba": "nincs ilyen"})
        if form.get("grant_type") == "refresh_token":
            if form.get("refresh_token") != tokens["current"]:
                return self.send_json(400, {"error": "invalid_grant"})
            return self.send_json(200, issue())
        challenge = codes.pop(form.get("code", ""), None)
        verifier = form.get("code_verifier", "").encode()
        if challenge and base64.urlsafe_b64encode(hashlib.sha256(verifier).digest()).rstrip(b"=").decode() == challenge:
            return self.send_json(200, issue())
        self.send_json(400, {"error": "invalid_grant"})


if __name__ == "__main__":
    print(f"Mini kamu KRÉTA: http://{HOST}:{PORT}", flush=True)
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()
