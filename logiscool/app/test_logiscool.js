// node test_logiscool.js            -> parser checks on small hand-written samples
// node test_logiscool.js <ics-url>  -> parses the live timetable and prints the next days
const L = require("./ui/logiscool.js");
const assert = require("assert");

const ics = [
  "BEGIN:VCALENDAR",
  "BEGIN:VEVENT",
  "SUMMARY:W930DIA2 #17 Teszt Tanár",
  "DTSTART:20270123T093000Z",
  "DTEND:20270123T110000Z",
  "LOCATION:Terem3",
  String.raw`DESCRIPTION:Subject: digital.intelligence.112\nLesson: 16\nTrainers: Teszt `,
  " Tanár",
  "X-EVENTDATA-COURSETYPE_ID:abc123",
  "X-EVENTDATA-TRAINERS_FULLNAME:Teszt Tanár",
  "X-EVENTDATA-DELETED:false",
  "END:VEVENT",
  "BEGIN:VEVENT",
  "SUMMARY:törölt",
  "DTSTART:20270124T093000Z",
  "X-EVENTDATA-DELETED:true",
  "END:VEVENT",
  "END:VCALENDAR", ""].join("\r\n");

const ev = L.parseIcs(ics);
assert.strictEqual(ev.length, 1);
assert.strictEqual(ev[0].title, "W930DIA2 #17");
assert.strictEqual(ev[0].lesson, 16);
assert.strictEqual(ev[0].courseTypeId, "abc123");
assert.strictEqual(ev[0].start.getHours(), 9);   // wall-clock, not shifted from UTC
assert.strictEqual(ev[0].start.getMinutes(), 30);
assert.strictEqual(L.prettySubject(ev[0].subject), "Digital intelligence 112");
const days = L.upcomingDays(ev, new Date(2027, 0, 23, 12), 7);
assert.strictEqual(days.length, 1);
assert.strictEqual(L.upcomingDays(ev, new Date(2027, 0, 24), 7).length, 0);
// maxDays counts calendar days, not days that happen to have a class
const at = (d, h) => ({ start: new Date(2027, 0, d, h), end: new Date(2027, 0, d, h + 1) });
const spread = [at(1, 9), at(8, 9), at(15, 9), at(22, 9), at(29, 9)];
assert.strictEqual(L.upcomingDays(spread, new Date(2027, 0, 1, 12), 21).length, 3);
assert.strictEqual(L.nextEvent(spread, new Date(2027, 0, 1, 9, 30)), spread[0]);   // on right now
assert.strictEqual(L.nextEvent(spread, new Date(2027, 0, 1, 11)), spread[1]);
assert.strictEqual(L.nextEvent(spread, new Date(2027, 1, 1)), null);

assert.strictEqual(L.codeFromUrl("https://my.logiscool.com/auth/scoolcode?code=a%2Fb&state=%7B%7D"), "a/b");
assert.strictEqual(L.codeFromUrl("https://oauth.scoolcode.com/password-login"), "");
const env = L.parseEnvConfig('window._env_ = {\n  REACT_APP_API_URL: "https://api.x",\n  REACT_APP_CLIENT_SECRET: "s3",\n}');
assert.strictEqual(env.apiUrl, "https://api.x");
assert.strictEqual(env.clientSecret, "s3");
assert.strictEqual(env.clientId, "universe-profile");

const ts = { content: { entries: [
  { type: "group", duration: 10, content: { topic: "Bevezetés", entries: [
    { type: "text", content: "<p>Szia <b>gyerekek</b></p><img style='x' src=\"https://e/x.png\" width=20>" },
    { type: "code", content: { details: "<p>Írd be:</p>", code: "print(1<2)" } } ] } },
  { type: "group", duration: 5, content: { entries: [ { type: "quiz", content: {} } ] } } ] } };
const s = L.lessonSections(ts);
assert.strictEqual(s.length, 2);
assert.strictEqual(s[0].title, "Bevezetés");
assert.ok(s[0].html.includes('<img src="https://e/x.png" width="1000"/>'));
assert.ok(s[0].html.includes("print(1&lt;2)"));
assert.ok(!s[0].html.includes("<pre>"));   // Qt never wraps <pre>
assert.strictEqual(s[1].title, "Kvíz");

const tree = { curricula: [{ name: "B", subjects: [{ id: "s1" }] }, { name: "a", subjects: [{ id: "s2" }] }],
  subjects: [{ id: "s1", name: "Alap", courseTypes: [{ id: "c1", name: "DI", language: "hu", locale: "HU" }] }, { id: "s2", courseTypes: [] }] };
const cur = L.curriculaFromTree(tree);
assert.strictEqual(cur.length, 1);
assert.strictEqual(cur[0].subjects[0].courseTypes[0].label, "DI · hu-HU");
const les = L.lessonsOf([{ id: "x", lessonIndex: 2, name: "Ciklus" }, { id: "y", lessonIndex: 0 }, { id: "z", lessonIndex: 1, published: false }]);
assert.deepStrictEqual(les.map(l => l.title), ["2. óra: Ciklus"]);

// The timetable's subject -> the MyLogiscool course type with the same number.
const types = [
  { id: "open", name: "Open day for Digital Intelligence 112", version: 1 },
  { id: "v1", name: "112 - Digital Intelligence", version: 1 },
  { id: "v2", name: "112 - Digital Intelligence", version: 2 },
  { id: "other", name: "311 - Mix Basic", version: 9 }];
const subject = { key: "digital.intelligence.112", name: "Digital Intelligence 112 Kurzus" };
assert.strictEqual(L.matchCourseType(subject, types), "v2");
assert.strictEqual(L.matchCourseType(subject, types.slice().reverse()), "v2");
// a first candidate that ties with "nothing yet" used to throw
assert.strictEqual(L.matchCourseType({ key: "digital.intelligence.112", name: "" }, types), "v2");
assert.strictEqual(L.matchCourseType({ key: "no.number", name: "" }, types), "");
assert.strictEqual(L.matchCourseType(null, types), "");

console.log("ok");

if (process.argv[2]) {
  fetch(process.argv[2]).then(r => r.text()).then(t => {
    for (const d of L.upcomingDays(L.parseIcs(t), new Date(), 14)) {
      console.log(d.date.toDateString());
      for (const e of d.events) console.log("  ", e.start.toTimeString().slice(0, 5), e.title, "|", e.room, "|", L.prettySubject(e.subject), "| óra", e.lesson, "|", e.courseTypeId);
    }
  });
}
