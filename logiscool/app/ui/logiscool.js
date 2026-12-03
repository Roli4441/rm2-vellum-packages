// Pure helpers for the Logiscool app: the timetable (ICS), the lesson plan
// (timesheet JSON) and the HTML in it. No network here, so node can test it.

// MyLogiscool's public config. The tablet reads the live copy at login
// (envConfigUrl) and only falls back to these if that fails.
var envConfigUrl = "https://my.logiscool.com/env-config.js";
var redirectUri = "https://my.logiscool.com/auth/scoolcode";
var defaults = {
    apiUrl: "https://api.prod.scoolcode.com",
    oauthUrl: "https://oauth.scoolcode.com",
    clientId: "universe-profile",
    clientSecret: ""
};

// window._env_ = { REACT_APP_API_URL: "...", ... } -> {apiUrl, oauthUrl, clientId, clientSecret}
function parseEnvConfig(js) {
    function pick(name, fallback) {
        var m = new RegExp(name + "\\s*:\\s*\"([^\"]*)\"").exec(js);
        return m ? m[1] : fallback;
    }
    return {
        apiUrl: pick("REACT_APP_API_URL", defaults.apiUrl),
        oauthUrl: pick("REACT_APP_OAUTH_URL", defaults.oauthUrl),
        clientId: pick("REACT_APP_CLIENT_ID", defaults.clientId),
        clientSecret: pick("REACT_APP_CLIENT_SECRET", defaults.clientSecret)
    };
}

function authorizeUrl(env) {
    return env.oauthUrl + "/api/oauth/authorize?response_type=code&client_id=" + encodeURIComponent(env.clientId)
        + "&redirect_uri=" + encodeURIComponent(redirectUri) + "&state=" + encodeURIComponent("{}");
}

// The authorize step ends on redirectUri?code=...; anything else means no session.
function codeFromUrl(url) {
    var m = /[?&]code=([^&#]+)/.exec(url || "");
    return m ? decodeURIComponent(m[1]) : "";
}

// ---- Timetable (dashboard.logiscool.com ICS) ----

function unescapeIcs(v) {
    return v.replace(/\\n/gi, "\n").replace(/\\([,;\\])/g, "$1");
}

// Logiscool writes the wall-clock time with a "Z" on it (a 10:00 class is
// T100000Z), so the time is taken as local, not converted from UTC.
function parseIcsDate(v) {
    var m = /^(\d{4})(\d\d)(\d\d)(?:T(\d\d)(\d\d)(\d\d))?/.exec(v);
    if (!m) return null;
    return new Date(+m[1], +m[2] - 1, +m[3], +(m[4] || 0), +(m[5] || 0), +(m[6] || 0));
}

function parseIcs(text) {
    var lines = text.replace(/\r\n[ \t]/g, "").replace(/\n[ \t]/g, "").split(/\r?\n/);
    var events = [], ev = null;
    for (var i = 0; i < lines.length; i++) {
        var line = lines[i];
        if (line === "BEGIN:VEVENT") { ev = {}; continue; }
        if (line === "END:VEVENT") { if (ev) events.push(ev); ev = null; continue; }
        if (!ev) continue;
        var colon = line.indexOf(":");
        if (colon < 0) continue;
        var key = line.substring(0, colon).split(";")[0].toUpperCase();
        ev[key] = unescapeIcs(line.substring(colon + 1));
    }
    var out = [];
    for (var j = 0; j < events.length; j++) {
        var e = events[j];
        if (e["X-EVENTDATA-DELETED"] === "true" || e.STATUS === "CANCELLED") continue;
        var start = parseIcsDate(e.DTSTART || "");
        if (!start) continue;
        var desc = e.DESCRIPTION || "";
        var lesson = /Lesson:\s*(\d+)/.exec(desc);
        var subject = /Subject:\s*(\S+)/.exec(desc);
        var trainer = e["X-EVENTDATA-TRAINERS_FULLNAME"] || "";
        var title = (e.SUMMARY || "").trim();
        if (trainer && title.slice(-trainer.length) === trainer) title = title.slice(0, -trainer.length).trim();
        out.push({
            uid: e.UID || "",
            start: start,
            end: parseIcsDate(e.DTEND || "") || start,
            title: title,
            room: e.LOCATION || "",
            subject: subject ? subject[1] : "",
            lesson: lesson ? +lesson[1] : null,
            courseTypeId: e["X-EVENTDATA-COURSETYPE_ID"] || "",   // a CRM id, see matchCourseType
            subjectId: e["X-EVENTDATA-SUBJECT_ID"] || "",
            format: e["X-EVENTDATA-FORMAT"] || ""
        });
    }
    out.sort(function(a, b) { return a.start - b.start; });
    return out;
}

// Events from the start of `from`'s day for `maxDays` days, grouped by day: [{date, events: [...]}].
function upcomingDays(events, from, maxDays) {
    var dayStart = new Date(from.getFullYear(), from.getMonth(), from.getDate());
    var days = [];
    for (var i = 0; i < events.length; i++) {
        var e = events[i];
        if (e.end < dayStart) continue;
        if (e.start - dayStart >= maxDays * 86400000) break;
        var key = e.start.toDateString();
        if (!days.length || days[days.length - 1].key !== key) {
            days.push({ key: key, date: new Date(e.start.getFullYear(), e.start.getMonth(), e.start.getDate()), events: [] });
        }
        days[days.length - 1].events.push(e);
    }
    return days;
}

// The class that is on now, or else the next one; null when there is none left.
function nextEvent(events, now) {
    for (var i = 0; i < events.length; i++)
        if (events[i].end >= now) return events[i];
    return null;
}

// "digital.intelligence.112" -> "Digital intelligence 112"
function prettySubject(s) {
    if (!s) return "";
    var t = s.replace(/^event\./, "").replace(/[._-]+/g, " ").trim();
    return t.charAt(0).toUpperCase() + t.slice(1);
}

// ---- Curriculum ----

// Curricula from either /crm-curricula/tree or the legacy trio of calls, as
// [{name, subjects: [{name, courseTypes: [{id, label}]}]}].
function curriculaFromTree(tree) {
    var subjects = {};
    (tree.subjects || []).forEach(function(s) { subjects[s.id] = s; });
    return (tree.curricula || []).map(function(c) {
        return {
            name: c.name || "",
            subjects: (c.subjects || []).map(function(s) { return subjects[s.id] || s; })
                .filter(function(s) { return s && (s.courseTypes || []).length; })
                .map(function(s) { return { name: s.name || "", courseTypes: s.courseTypes.map(courseTypeOf) }; })
        };
    }).filter(function(c) { return c.subjects.length; }).sort(byName);
}

function curriculaFromLegacy(curricula, subjects, courseTypes) {
    return curricula.map(function(c) {
        return {
            name: c.name || "",
            subjects: subjects.filter(function(s) { return s.curriculum === c.id; })
                .map(function(s) {
                    return {
                        name: s.name || "",
                        courseTypes: courseTypes.filter(function(t) { return t.subject === s.id; }).map(courseTypeOf)
                    };
                }).filter(function(s) { return s.courseTypes.length; }).sort(byName)
        };
    }).filter(function(c) { return c.subjects.length; }).sort(byName);
}

function byName(a, b) { return a.name.toLowerCase() < b.name.toLowerCase() ? -1 : a.name.toLowerCase() > b.name.toLowerCase() ? 1 : 0; }

// MyLogiscool labels a course type "hu-HU | v2 | edition"; the name comes first here.
function courseTypeOf(t) {
    var bits = [];
    if (t.name) bits.push(t.name);
    if (t.language || t.locale) bits.push([t.language, t.locale].filter(Boolean).join("-"));
    if (t.version) bits.push(String(t.version));
    if (t.edition) bits.push(t.edition);
    return { id: t.id || t._id, label: bits.join(" · ") || String(t.id || t._id) };
}

// /course-types/<id>/lessons -> [{id, index, timesheet, title, sub}]. The list
// already names each lesson's timesheet; /lessons/<index> is a server error
// (it wants the lesson id), so the plan is read straight from /files/<timesheet>.
function lessonsOf(list) {
    return (list || []).filter(function(l) { return l.published !== false && (l.lessonIndex === undefined || l.lessonIndex > 0); })
        .map(function(l) {
            var index = l.lessonIndex !== undefined ? l.lessonIndex : l.index;
            var name = l.summary || l.title || l.name || "";
            return { id: l.id || l._id, index: index, timesheet: l.hideTimesheet ? "" : l.timesheet || "",
                     title: (index !== undefined ? index + ". óra" : "Óra") + (name ? ": " + name : ""),
                     sub: l.description || "" };
        }).sort(function(a, b) { return (a.index || 0) - (b.index || 0); });
}

// The timetable's course type is a CRM id that the MyLogiscool API refuses (403),
// and the CRM subjects carry no link to the MyLogiscool course types. They share
// the course number ("digital.intelligence.112" / "MIX 311 Kurzus" ->
// "112 - Digital Intelligence" / "Mix Basic with Scoolcode Python (311)"), so
// that and the subject's words pick it. -> course type id, or "" if unsure.
function matchCourseType(crmSubject, courseTypes) {
    if (!crmSubject) return "";
    var text = ((crmSubject.key || "") + " " + (crmSubject.name || "")).toLowerCase();
    var num = /(?:^|\D)(\d{3})(?:\D|$)/.exec(text);
    if (!num) return "";
    var event = /event|open-day|camp|workshop/.test(text);
    var words = text.split(/[^a-z]+/).filter(function(w) { return w.length > 3 && ["kurzus", "digit", "hun"].indexOf(w) < 0; });
    var best = null, bestScore = -1;
    courseTypes.forEach(function(c) {
        var name = ((c.name || "") + " " + (c.internalName || "")).toLowerCase();
        if (!new RegExp("(^|\\D)" + num[1] + "(\\D|$)").test(name)) return;
        var score = 0;
        words.forEach(function(w) { if (name.indexOf(w) >= 0) score += 2; });
        if (/open day|camp|workshop/.test(name) !== event) score -= 5;
        if (score > bestScore || (best && score === bestScore && (+c.version || 0) > (+best.version || 0))) { best = c; bestScore = score; }
    });
    return best ? best.id : "";
}

// ---- Lesson plan (timesheet) ----

// timesheet.content.entries: groups ({type: "group", duration, content: {topic, entries}})
// or single entries. -> [{title, minutes, html}]
function lessonSections(timesheet) {
    var entries = (timesheet && timesheet.content && timesheet.content.entries) || [];
    return entries.map(function(g) {
        if (g.type !== "group") return { title: entryTitle(g), minutes: +g.duration || 0, html: entryHtml(g) };
        var inner = (g.content && g.content.entries) || [];
        var topic = (g.content && g.content.topic) || "";
        if (!topic && inner[0] && inner[0].type === "quiz") topic = "Kvíz";
        return {
            title: topic,
            minutes: +g.duration || 0,
            html: inner.map(entryHtml).filter(Boolean).join("<hr/>")
        };
    }).filter(function(sec) { return sec.title || sec.html; });
}

function entryTitle(e) {
    var names = { text: "", task: "Feladat", quiz: "Kvíz", challenge: "Kihívás", video: "Videó", code: "Kód",
                  "secret-code": "Titkos kód", "block-tree": "Blokkfa", status: "" };
    return names[e.type] !== undefined ? names[e.type] : e.type || "";
}

function entryHtml(e) {
    var c = e.content || {};
    switch (e.type) {
    case "text": return cleanHtml(typeof c === "string" ? c : c.text || "");
    // Not <pre>: Qt's rich text never wraps it, and a long line would run off the page.
    case "code": return cleanHtml(c.details || "") + "<p style=\"white-space: pre-wrap; font-family: monospace\">" + escapeHtml(c.code || "") + "</p>";
    case "video": return cleanHtml(c.details || "") + "<p><i>▶ Videó (" + escapeHtml(c.source || "") + ") – a tableten nem játszható le</i></p>";
    case "task": return cleanHtml(c.details || "") + "<p><i>Feladat a MyLogiscoolban" + (c.project_kind ? " (" + escapeHtml(c.project_kind) + ")" : "") + "</i></p>";
    case "quiz": return "<p><b>Kvíz</b>" + (c.quizName ? ": " + escapeHtml(c.quizName) : "") + "</p>";
    case "status": return "";
    default:
        var label = entryTitle(e);
        return (c.details ? cleanHtml(c.details) : "") + (label ? "<p><i>" + escapeHtml(label) + "</i></p>" : "");
    }
}

function escapeHtml(s) {
    return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

// Qt's rich text knows a subset of HTML. Scripts and styles go, and every
// picture is drawn at `imageWidth` (the page width) so none runs off the page.
function cleanHtml(html, imageWidth) {
    var w = imageWidth || 1000;
    return String(html)
        .replace(/<(script|style)[\s\S]*?<\/\1>/gi, "")
        .replace(/<img\b([^>]*)>/gi, function(all, attrs) {
            var src = /\bsrc\s*=\s*("[^"]*"|'[^']*')/i.exec(attrs);
            return src ? "<br/><img src=" + src[1] + " width=\"" + w + "\"/><br/>" : "";
        });
}

if (typeof module !== "undefined") {
    module.exports = {
        parseEnvConfig: parseEnvConfig, authorizeUrl: authorizeUrl, codeFromUrl: codeFromUrl,
        parseIcs: parseIcs, upcomingDays: upcomingDays, nextEvent: nextEvent, prettySubject: prettySubject,
        curriculaFromTree: curriculaFromTree, curriculaFromLegacy: curriculaFromLegacy, lessonsOf: lessonsOf,
        matchCourseType: matchCourseType,
        lessonSections: lessonSections, cleanHtml: cleanHtml
    };
}
