"""Offline tests of the ICS parser: python -m unittest test_calendar (no network)."""

import datetime
import importlib.util
import os
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("rmcal", os.path.join(HERE, "remarkable-calendar.py"))
rmcal = importlib.util.module_from_spec(spec)
spec.loader.exec_module(rmcal)

D = datetime.date
DT = datetime.datetime


def ics(*events):
    return "BEGIN:VCALENDAR\n" + "\n".join("BEGIN:VEVENT\n" + e.strip() + "\nEND:VEVENT" for e in events) + "\nEND:VCALENDAR"


def starts(text, first, last):
    return [e["dtstart"] for e in rmcal.parse_ics(text, first, last)]


class ParseIcs(unittest.TestCase):
    def test_valarm_does_not_overwrite_the_event(self):
        text = ics("""
SUMMARY:Fogorvos
DTSTART:20261204T090000
DESCRIPTION:Hozd a leleteket
BEGIN:VALARM
ACTION:DISPLAY
DESCRIPTION:This is an event reminder
END:VALARM
""")
        (e,) = rmcal.parse_ics(text, D(2026, 12, 1), D(2026, 12, 14))
        self.assertEqual(e["description"], "Hozd a leleteket")

    def test_description_keeps_its_first_line(self):
        text = ics("SUMMARY:Edzés\nDTSTART:20261204T090000\nDESCRIPTION:Első sor\nMásodik sor")
        (e,) = rmcal.parse_ics(text, D(2026, 12, 1), D(2026, 12, 14))
        self.assertEqual(rmcal._event_detail(e), "Első sor")

    def test_exdate_removes_an_occurrence(self):
        text = ics("""
UID:a
SUMMARY:Óra
DTSTART:20261201T100000
RRULE:FREQ=DAILY
EXDATE:20261203T100000
""")
        got = starts(text, D(2026, 12, 1), D(2026, 12, 4))
        self.assertEqual([d.day for d in got], [1, 2, 4])

    def test_recurrence_id_moves_an_occurrence(self):
        text = ics("""
UID:a
SUMMARY:Óra
DTSTART:20261201T100000
RRULE:FREQ=DAILY
""", """
UID:a
SUMMARY:Óra
RECURRENCE-ID:20261202T100000
DTSTART:20261202T150000
""")
        got = starts(text, D(2026, 12, 1), D(2026, 12, 3))
        self.assertEqual(got, [DT(2026, 12, 1, 10), DT(2026, 12, 2, 15), DT(2026, 12, 3, 10)])

    def test_cancelled_occurrence_is_gone(self):
        text = ics("UID:a\nSUMMARY:Óra\nDTSTART:20261201T100000\nRRULE:FREQ=DAILY",
                   "UID:a\nSUMMARY:Óra\nRECURRENCE-ID:20261202T100000\nDTSTART:20261202T100000\nSTATUS:CANCELLED")
        self.assertEqual([d.day for d in starts(text, D(2026, 12, 1), D(2026, 12, 3))], [1, 3])

    def test_weekly_byday(self):
        # 2026-11-30 is a Monday.
        text = ics("SUMMARY:Edzés\nDTSTART:20261130T180000\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR")
        got = starts(text, D(2026, 11, 30), D(2026, 12, 9))
        self.assertEqual([d.day for d in got], [30, 2, 4, 7, 9])

    def test_weekly_count_counts_every_day(self):
        text = ics("SUMMARY:Edzés\nDTSTART:20261130T180000\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=4")
        self.assertEqual([d.day for d in starts(text, D(2026, 11, 30), D(2026, 12, 20))], [30, 2, 4, 7])

    def test_monthly_nth_weekday(self):
        text = ics("SUMMARY:Klub\nDTSTART:20261110T180000\nRRULE:FREQ=MONTHLY;BYDAY=2TU")
        self.assertEqual(starts(text, D(2026, 12, 1), D(2026, 12, 31)), [DT(2026, 12, 8, 18)])

    def test_month_end_does_not_drift(self):
        text = ics("SUMMARY:Számla\nDTSTART;VALUE=DATE:20260131\nRRULE:FREQ=MONTHLY")
        self.assertEqual(starts(text, D(2026, 2, 1), D(2026, 3, 31)), [D(2026, 3, 31)])

    def test_old_daily_start_still_shows(self):
        text = ics("SUMMARY:Gyógyszer\nDTSTART:20200101T080000\nRRULE:FREQ=DAILY")
        got = starts(text, D(2026, 12, 3), D(2026, 12, 5))
        self.assertEqual([d.day for d in got], [3, 4, 5])

    def test_overnight_occurrence_reaches_into_today(self):
        text = ics("SUMMARY:Ügyelet\nDTSTART:20261201T220000\nDTEND:20261202T060000\nRRULE:FREQ=DAILY")
        got = starts(text, D(2026, 12, 3), D(2026, 12, 3))
        self.assertEqual(got, [DT(2026, 12, 2, 22), DT(2026, 12, 3, 22)])

    def test_malformed_event_is_skipped(self):
        text = ics("SUMMARY:Rossz\nDTSTART:2026", "SUMMARY:Rossz2\nDTSTART:20261204T09",
                   "SUMMARY:Jó\nDTSTART:20261204T090000\nRRULE:FREQ=DAILY;COUNT=x;INTERVAL=y")
        got = rmcal.parse_ics(text, D(2026, 12, 4), D(2026, 12, 4))
        self.assertEqual([e["summary"] for e in got], ["Jó"])

    def test_utc_and_tzid(self):
        text = ics("SUMMARY:A\nDTSTART:20261204T090000Z", "SUMMARY:B\nDTSTART;TZID=Nincs/Ilyen:20261204T090000")
        a, b = sorted(rmcal.parse_ics(text, D(2026, 12, 3), D(2026, 12, 5)), key=lambda e: e["summary"])
        want = DT(2026, 12, 4, 9, tzinfo=datetime.timezone.utc).astimezone().replace(tzinfo=None)
        self.assertEqual(a["dtstart"], want)
        self.assertEqual(b["dtstart"], DT(2026, 12, 4, 9))  # unknown zone: taken as local time


class Config(unittest.TestCase):
    def test_percent_in_url(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "c.conf")
            with open(path, "w") as fh:
                fh.write("[calendar]\nics_url = https://example.com/ical/a%40b/basic.ics\n")
            self.assertEqual(rmcal.load_config(path).get("ics_url"), "https://example.com/ical/a%40b/basic.ics")


if __name__ == "__main__":
    unittest.main()
