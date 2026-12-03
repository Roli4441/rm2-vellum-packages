import QtQuick 2.15
import QtCore
import "Theme.js" as Theme
import "Cache.js" as Cache
import "logiscool.js" as L

// Logiscool: the trainer's timetable (dashboard ICS feed) and the MyLogiscool
// teaching material (lesson plans). No backend: the tablet talks to Logiscool
// itself. ICS_URL is filled in by build.py. Shared look: design/README.md.
AppWindow {
    id: root

    property string icsUrl: "@ICS_URL@"
    // Overridable for dev/test_app.qml, which runs the app against dev/mock_logiscool.py.
    property string envConfigUrl: L.envConfigUrl
    property string configDir: "file:///home/root/.config"

    // The login, kept between runs. The password only when "remember" is ticked.
    Settings {
        id: store
        location: root.configDir + "/logiscool-app.ini"
        property string token: ""
        property string username: ""
        property string password: ""
        property bool remember: true
    }

    property string view: icsUrl !== "" ? "timetable" : "browse"   // timetable | browse | lesson | login
    property string lastView: view
    property string loginReturn: view   // where the login page goes back to
    property string status: ""
    property var env: null

    property var days: []
    property var events: []
    // The class that is on now or comes next, and the line above it; checked every minute.
    property var nextClass: null
    property string nextNote: ""
    property var timetableLoaded: null

    // Browse levels: [{title, items: [{label, sub, action}]}]; the last is shown.
    property var levels: []
    property var curricula: null

    // The open lesson.
    property string courseTypeId: ""
    property string courseLabel: ""
    property var lessonList: []        // from /course-types/<id>/lessons, for prev/next
    property string lessonListFor: ""  // the course type lessonList belongs to
    property int lessonIndex: 0
    property string lessonTitle: ""
    property var sections: []

    property string openingKey: ""     // the lesson being opened
    property var afterLogin: []         // what to run once logged in, every waiting call
    property bool loggingIn: false      // a silent re-login is running
    property string loginMessage: ""
    property bool loginBusy: false

    // ---------- Network ----------

    // One XHR with a timeout; done(xhr) is called once, xhr.status 0 on failure.
    // onHeaders(xhr) may look at the headers but must not stop the request.
    // No abort() anywhere: it can crash Qt (and with it xochitl); a late answer is ignored.
    function request(method, url, body, done, onHeaders) {
        var xhr = new XMLHttpRequest();
        var finished = false;
        var timer = Qt.createQmlObject('import QtQuick 2.15; Timer { interval: 45000 }', root);
        function finish() {
            if (finished) return;
            finished = true;
            timer.stop();
            timer.destroy(1000);
            done(xhr);
        }
        timer.triggered.connect(function() {
            if (finished) return;
            finished = true;      // whatever arrives later is ignored
            timer.destroy(1000);
            done({ status: 0, responseText: "", responseURL: "", getResponseHeader: function() { return null; } });
        });
        xhr.onreadystatechange = function() {
            if (finished) return;
            if (xhr.readyState === XMLHttpRequest.HEADERS_RECEIVED && onHeaders) onHeaders(xhr);
            else if (xhr.readyState === XMLHttpRequest.DONE) finish();
        };
        xhr.open(method, url);
        if (body !== null) xhr.setRequestHeader("Content-Type", "application/json");
        xhr.send(body === null ? null : JSON.stringify(body));
        timer.start();
    }

    function fail(message) { status = "Hiba: " + message; }

    // "Hiba: … · mentett adat: 07:12" while the saved copy is on screen.
    function failSaved(message, saved) { status = "Hiba: " + message + " · mentett adat: " + Cache.when(saved); }

    function netError(xhr, what) {
        return xhr.status === 0 ? what + " nem érhető el (nincs wifi?)" : what + " hibát adott: HTTP " + xhr.status;
    }

    function withEnv(next) {
        if (env) { next(); return; }
        request("GET", envConfigUrl, null, function(xhr) {
            env = L.parseEnvConfig(xhr.status === 200 ? xhr.responseText : "");
            next();
        });
    }

    // MyLogiscool's own login, step by step: password -> session cookie ->
    // authorization code -> access token.
    function login(username, password, done) {
        withEnv(function() {
            // Not kept: the next try downloads the settings again.
            if (!env.clientSecret) { env = null; done("nem sikerült letölteni a MyLogiscool beállításait"); return; }
            var auth = L.authorizeUrl(env);
            request("POST", env.oauthUrl + "/api/login",
                    { username: username, password: password, json: true, redirectUri: auth }, function(xhr) {
                if (xhr.status !== 200) { done(netError(xhr, "a Logiscool belépés")); return; }
                var res = {};
                try { res = JSON.parse(xhr.responseText); } catch (e) {}
                if (!res.success) {
                    var err = res.error && res.error.message ? res.error.message : res.error;
                    done(err === "invalid_credentials" ? "Hibás felhasználónév vagy jelszó."
                         : err === "disabled" ? "Ez a fiók le van tiltva."
                         : err === "expired" ? "A fiók lejárt."
                         : "A belépés nem sikerült (" + (err || "ismeretlen hiba") + ").");
                    return;
                }
                var code = "";
                request("GET", auth, null, function(xhr2) {
                    code = code || L.codeFromUrl(xhr2.responseURL);
                    if (!code) { done("A Logiscool nem adott belépőkódot (a munkamenet nem maradt meg)."); return; }
                    request("POST", env.oauthUrl + "/api/oauth/token", {
                        code: code, grant_type: "authorization_code", client_id: env.clientId,
                        client_secret: env.clientSecret, redirect_uri: L.redirectUri
                    }, function(xhr3) {
                        var tok = "";
                        try { tok = JSON.parse(xhr3.responseText).access_token || ""; } catch (e) {}
                        if (!tok) { done(netError(xhr3, "a token kérése")); return; }
                        store.token = tok;
                        done("");
                    });
                }, function(h) {
                    // The redirect carrying the code, in case it is not followed.
                    code = code || L.codeFromUrl(h.getResponseHeader("Location"));
                });
            });
        });
    }

    // GET on the Scoolcode API. A missing or expired token logs in again
    // (silently with a remembered password, otherwise through the login page)
    // and then repeats the call. retried (or quiet): never shows the login page.
    function api(path, done, retried) {
        if (store.token === "") {
            if (retried) done(null, { status: 401 });
            else needLogin("", function() { api(path, done, true); });
            return;
        }
        var used = store.token;
        withEnv(function() {
            var url = env.apiUrl + path + (path.indexOf("?") >= 0 ? "&" : "?") + "access_token=" + encodeURIComponent(store.token);
            request("GET", url, null, function(xhr) {
                if (xhr.status === 200) {
                    var data;
                    try { data = JSON.parse(xhr.responseText); } catch (e) { done(null, { status: 502 }); return; }
                    done(data, xhr);
                } else if ((xhr.status === 401 || xhr.status === 403) && !retried) {
                    // Another call has logged in again meanwhile: only repeat with its token.
                    if (store.token !== used && store.token !== "") { api(path, done, true); return; }
                    store.token = "";
                    needLogin("Lejárt a Logiscool belépés, lépj be újra.", function() { api(path, done, true); });
                } else done(null, xhr);
            });
        });
    }

    function needLogin(message, then) {
        afterLogin = afterLogin.concat([then]);
        if (loggingIn || view === "login") return;   // that login will run this one too
        if (store.remember && store.username !== "" && store.password !== "") {
            status = "Újra belépés…";
            loggingIn = true;
            login(store.username, store.password, function(err) {
                loggingIn = false;
                if (err === "") { status = ""; runAfterLogin(); }
                else showLogin(err);
            });
        } else showLogin(message);
    }

    function showLogin(message) {
        loginMessage = message;
        loginBusy = false;
        if (view !== "login") loginReturn = view;
        view = "login";
    }

    function runAfterLogin() {
        var then = afterLogin;
        afterLogin = [];
        then.forEach(function(f) { f(); });
    }

    // Without a login the waiting calls still run: they fail and fall back to their saved copies.
    function cancelLogin() {
        view = loginReturn;
        status = "";
        runAfterLogin();
    }

    function submitLogin(username, password, remember) {
        loginBusy = true;
        login(username, password, function(err) {
            loginBusy = false;
            if (err !== "") { loginMessage = err; return; }
            store.username = username;
            store.remember = remember;
            store.password = remember ? password : "";
            view = loginReturn;
            status = "";
            runAfterLogin();
            var ics = Cache.load("logiscool/ics");
            if (ics) prefetch(L.parseIcs(ics.value));
        });
    }

    function logout() {
        store.token = "";
        store.password = "";
        afterLogin = [];
        // The teaching material belongs to the account; the timetable feed needs no login and stays.
        ["logiscool/lesson", "logiscool/curricula", "logiscool/catalog"].forEach(function(p) { Cache.prune(p, 0); });
        curricula = null;
        levels = [];
        lessonList = [];
        lessonListFor = "";
        status = "Kiléptél. A jelszót és a mentett tananyagot is töröltem.";
    }

    // ---------- Timetable ----------

    function showIcs(text) {
        events = L.parseIcs(text);
        days = L.upcomingDays(events, new Date(), 21);
        timetableLoaded = new Date();
        updateNext();
        return events;
    }

    function updateNext() {
        var now = new Date();
        var e = L.nextEvent(events, now);
        // Further than the list shows is not "next" on this screen.
        if (e && e.start - now > 21 * 86400000) e = null;
        var note = !e ? "" : e.start <= now ? "Most tart · " + Qt.formatTime(e.end, "HH:mm") + "-ig"
            : "Következő óra · " + dayLabel(new Date(e.start.getFullYear(), e.start.getMonth(), e.start.getDate()))
              + " " + Qt.formatTime(e.start, "HH:mm");
        if (note !== nextNote) { nextClass = e; nextNote = note; }
    }

    // Day headings and classes in one list, for the Pager.
    function timetableRows() {
        var rows = [];
        days.forEach(function(d) {
            rows.push({ day: d.date });
            d.events.forEach(function(e) { rows.push({ event: e }); });
        });
        return rows;
    }

    function dayLabel(d) {
        var today = new Date();
        var diff = Math.round((d - new Date(today.getFullYear(), today.getMonth(), today.getDate())) / 86400000);
        var hu = Qt.locale("hu_HU");
        var name = diff === 0 ? "Ma" : diff === 1 ? "Holnap" : hu.dayName(d.getDay());
        return name.charAt(0).toUpperCase() + name.slice(1) + ", " + hu.toString(d, "MMMM d.");
    }

    function loadTimetable() {
        if (icsUrl === "") return;
        var saved = Cache.load("logiscool/ics");
        if (saved && !timetableLoaded) showIcs(saved.value);
        // The half-hourly refresh also runs under a lesson or the browser: their status line is theirs.
        if (view === "timetable") status = "Órarend frissítése…";
        request("GET", icsUrl, null, function(xhr) {
            var shown = view === "timetable";
            // An error page with 200 is not a timetable and must not replace the saved one.
            if (xhr.status !== 200 || xhr.responseText.indexOf("BEGIN:VCALENDAR") < 0) {
                var what = xhr.status === 200 ? "az órarend címe nem naptárat adott" : netError(xhr, "az órarend");
                // Read again, so "Ma" and the past days move on a tablet that stays open offline.
                if (saved) showIcs(saved.value);
                if (!shown) return;
                if (saved) failSaved(what, saved.saved);
                else fail(what);
                return;
            }
            Cache.save("logiscool/ics", xhr.responseText);
            prefetch(showIcs(xhr.responseText));
            if (shown) status = "Frissítve " + Qt.formatTime(timetableLoaded, "HH:mm");
        });
    }

    // The plans of the next week's classes, so they open without wifi too.
    function prefetch(events) {
        if (store.token === "") return;
        var now = new Date(), until = new Date(Date.now() + 8 * 86400000);
        var soon = events.filter(function(e) { return e.subjectId && e.lesson !== null && e.end >= now && e.start <= until; });
        if (!soon.length) return;
        loadCatalog(function(catalog) {
            if (!catalog) return;
            var seen = {};
            soon.forEach(function(e) {
                var id = courseTypeFor(catalog, e), key = id + "/" + e.lesson;
                if (!id || seen[key]) return;
                seen[key] = true;
                fetchLesson(id, e.lesson, function() {}, true);
            });
        }, true);
    }

    // ---------- Curriculum ----------

    // The saved list is used unless `force` (the Frissítés button).
    function openBrowse(force) {
        view = "browse";
        openingKey = "";
        if (curricula && !force) { if (!levels.length) showCurricula(); return; }
        var saved = Cache.load("logiscool/curricula");
        if (saved && !force) { curricula = saved.value; showCurricula(); return; }
        status = "Tananyag betöltése…";
        function got(list) {
            curricula = list;
            Cache.save("logiscool/curricula", list);
            levels = [];
            showCurricula();
        }
        function failed(xhr, what) {
            if (saved) {
                curricula = saved.value;
                if (!levels.length) showCurricula();
                failSaved(netError(xhr, what), saved.saved);
            } else fail(netError(xhr, what));
        }
        api("/crm-curricula/tree", function(tree, xhr) {
            if (tree && tree.curricula && tree.curricula.length) { got(L.curriculaFromTree(tree)); return; }
            if (!tree && xhr.status === 0) { failed(xhr, "a tananyaglista"); return; }
            // Accounts without the CRM curriculum see the older list.
            api("/curricula?published=true", function(c, x1) {
                if (!c) { failed(x1, "a tananyaglista"); return; }
                api("/subjects?published=true", function(s, x2) {
                    if (!s) { failed(x2, "a tantárgylista"); return; }
                    api("/course-types?published=true", function(t, x3) {
                        if (!t) { failed(x3, "a kurzuslista"); return; }
                        got(L.curriculaFromLegacy(c, s, t));
                    });
                });
            });
        });
    }

    function showCurricula() {
        status = curricula.length ? "" : "Nincs elérhető tananyag ezzel a fiókkal.";
        levels = [{ title: "Tananyag", items: curricula.map(function(c) {
            return { label: c.name, sub: c.subjects.length + " tantárgy", action: function() { pushSubjects(c); } };
        }) }];
    }

    function pushSubjects(c) {
        pushLevel(c.name, c.subjects.map(function(s) {
            return { label: s.name, sub: s.courseTypes.length + " kurzus", action: function() { pushCourseTypes(s); } };
        }));
    }

    function pushCourseTypes(s) {
        if (s.courseTypes.length === 1) { pushLessons(s.courseTypes[0].id, s.name); return; }
        pushLevel(s.name, s.courseTypes.map(function(t) {
            return { label: t.label, sub: "", action: function() { pushLessons(t.id, s.name + " · " + t.label); } };
        }));
    }

    function pushLessons(id, label) {
        status = "Órák betöltése…";
        var depth = levels.length;
        loadLessonList(id, function(list) {
            if (levels.length !== depth) return;   // tapped twice, or went back meanwhile
            if (status === "Órák betöltése…") status = list.length ? "" : "Ehhez a kurzushoz nincs közzétett óra.";
            pushLevel(label, list.map(function(l) {
                return { label: l.title, sub: l.sub, action: function() { openLesson(id, label, l.index); } };
            }));
        });
    }

    function loadLessonList(id, done) {
        if (lessonListFor === id && lessonList.length) { done(lessonList); return; }
        getLessons(id, function(list, err, saved) {
            if (!list) { fail(err); return; }
            if (saved) failSaved(err, saved);
            lessonListFor = id;
            lessonList = list;
            done(lessonList);
        });
    }

    function pushLevel(title, items) {
        levels = levels.concat([{ title: title, items: items }]);
    }

    function back() {
        openingKey = "";
        if (view === "lesson") { view = lastView === "lesson" ? "browse" : lastView; return; }
        if (levels.length > 1) levels = levels.slice(0, -1);
    }

    // A course type's lessons (saved copy when offline): done(list) or done(null, error).
    function getLessons(id, done, quiet) {
        api("/course-types/" + id + "/lessons?published=true", function(list, xhr) {
            if (list) {
                var lessons = L.lessonsOf(list);
                Cache.save("logiscool/lessons/" + id, lessons);
                done(lessons);
                return;
            }
            var saved = Cache.load("logiscool/lessons/" + id);
            if (saved) done(saved.value, netError(xhr, "az óralista"), saved.saved);
            else done(null, netError(xhr, "az óralista"));
        }, quiet);
    }

    // Lesson `index` of a course type: its timesheet (the plan itself), named by the
    // lesson list. done(plan) or done(null, error); every plan is saved.
    // quiet: no login page if the token is gone (background prefetch).
    function fetchLesson(id, index, done, quiet) {
        getLessons(id, function(list, err) {
            if (!list) { done(null, err); return; }
            var lesson = null;
            list.forEach(function(l) { if (l.index === index) lesson = l; });
            if (!lesson) { done(null, "ebben a kurzusban nincs " + index + ". óra"); return; }
            if (!lesson.timesheet) { done(null, "ennek az órának nincs óravázlata"); return; }
            api("/files/" + lesson.timesheet + "/data", function(ts, xhr) {
                if (!ts) { done(null, netError(xhr, "az óravázlat")); return; }
                var plan = { title: lesson.title, sections: L.lessonSections(ts) };
                Cache.save("logiscool/lesson/" + id + "/" + index, plan);
                Cache.prune("logiscool/lesson/", 80);
                done(plan);
            }, quiet);
        }, quiet);
    }

    function showLesson(id, index, plan) {
        courseTypeId = id;
        lessonIndex = index;
        lessonTitle = plan.title;
        sections = plan.sections;
        if (view !== "lesson") lastView = view;
        view = "lesson";
        lessonPage.toTop();
    }

    // A saved plan shows at once; the fresh one replaces it when it arrives.
    function openLesson(id, label, index) {
        courseLabel = label;
        openingKey = id + "/" + index;
        var saved = Cache.load("logiscool/lesson/" + openingKey);
        if (saved) showLesson(id, index, saved.value);
        status = saved ? "Frissítés… · mentett adat: " + Cache.when(saved.saved) : "Óra betöltése…";
        fetchLesson(id, index, function(plan, err) {
            if (openingKey !== id + "/" + index) return;   // another lesson was opened meanwhile
            if (plan) {
                // The same plan is already being read: leave the page where it is.
                if (!saved || JSON.stringify(plan) !== JSON.stringify(saved.value)) showLesson(id, index, plan);
                status = plan.sections.length ? "" : "Az óravázlat üres.";
            } else if (saved) failSaved(err, saved.saved);
            else { fail(err); return; }
            if (lessonListFor !== id) loadLessonList(id, function() {});
        });
    }

    function stepLesson(delta) {
        if (lessonListFor !== courseTypeId || !lessonList.length) {
            var id = courseTypeId;
            loadLessonList(id, function() { if (lessonList.length && courseTypeId === id) stepLesson(delta); });
            return;
        }
        for (var i = 0; i < lessonList.length; i++)
            if (lessonList[i].index === lessonIndex && lessonList[i + delta]) {
                openLesson(courseTypeId, courseLabel, lessonList[i + delta].index);
                return;
            }
    }

    // What maps a timetable class (CRM subject) to a MyLogiscool course type:
    // the CRM subjects and the course types. done(catalog) or done(null, error).
    function loadCatalog(done, quiet) {
        var saved = Cache.load("logiscool/catalog");
        if (saved && Date.now() - saved.saved < 7 * 86400000) { done(saved.value); return; }
        api("/crm-curricula/tree", function(tree, xhr) {
            api("/course-types?published=true", function(types, xhr2) {
                if (!tree || !types) {
                    if (saved) done(saved.value);
                    else done(null, netError(tree ? xhr2 : xhr, "a kurzuslista"));
                    return;
                }
                var catalog = {
                    subjects: (tree.subjects || []).map(function(s) { return { id: s.id, key: s.key || "", name: s.name || "" }; }),
                    courseTypes: types.map(function(c) { return { id: c.id, name: c.name || "", internalName: c.internalName || "", version: c.version || 0 }; })
                };
                Cache.save("logiscool/catalog", catalog);
                done(catalog);
            }, quiet);
        }, quiet);
    }

    function courseTypeFor(catalog, e) {
        var subject = null;
        catalog.subjects.forEach(function(s) { if (s.id === e.subjectId) subject = s; });
        return L.matchCourseType(subject, catalog.courseTypes);
    }

    // A class from the timetable straight to its lesson plan.
    function openFromTimetable(e) {
        if (!e.subjectId || e.lesson === null) { status = "Ehhez az alkalomhoz nincs tananyag megadva."; return; }
        status = "Óra keresése…";
        loadCatalog(function(catalog, err) {
            if (!catalog) { fail(err); return; }
            var id = courseTypeFor(catalog, e);
            if (!id) { status = "Ehhez az órához nem találtam kurzust a Tananyagban (" + L.prettySubject(e.subject) + ")."; return; }
            openLesson(id, e.title + " · " + L.prettySubject(e.subject), e.lesson);
        });
    }

    function refresh() {
        if (view === "timetable") loadTimetable();
        else if (view === "lesson") openLesson(courseTypeId, courseLabel, lessonIndex);
        else openBrowse(true);
    }

    Component.onCompleted: {
        if (icsUrl !== "") loadTimetable(); else openBrowse();
    }

    // The timetable refreshes itself while the app stays open.
    Timer { interval: 30 * 60 * 1000; repeat: true; running: root.icsUrl !== ""; onTriggered: root.loadTimetable() }
    Timer { interval: 60000; repeat: true; running: root.icsUrl !== ""; onTriggered: root.updateNext() }

    // Minutes of the open plan: all of it, and where section i starts.
    readonly property int totalMinutes: sections.reduce(function(sum, s) { return sum + (s.minutes || 0); }, 0)
    function minutesBefore(i) {
        var sum = 0;
        for (var k = 0; k < i; k++) sum += sections[k].minutes || 0;
        return sum;
    }

    // ---------- Screens ----------

    Header {
        id: header
        visible: root.view !== "login"
        title: "Logiscool"
        titleSize: 64
        status: root.status !== "" ? root.status
              : store.token !== "" ? "Belépve: " + store.username : "Nincs belépve a MyLogiscoolba"
        PillButton {
            visible: root.icsUrl !== ""
            label: "Órarend"; selected: root.view === "timetable"
            onClicked: { root.view = "timetable"; root.openingKey = ""; root.status = ""; }
        }
        PillButton {
            label: "Tananyag"; selected: root.view === "browse"
            onClicked: root.openBrowse(false)
        }
        PillButton { label: "Frissítés"; onClicked: root.refresh() }
        PillButton { label: "Bezár"; onClicked: root.close() }
    }

    Item {
        id: content
        visible: root.view !== "login"
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: parent.bottom
                  leftMargin: Theme.margin; rightMargin: Theme.margin; bottomMargin: Theme.margin; topMargin: Theme.gap }

        // ----- Timetable -----
        Card {
            id: nextCard
            visible: root.view === "timetable" && root.nextClass !== null
            width: parent.width
            height: visible ? 170 : 0
            onClicked: root.openFromTimetable(root.nextClass)
            Column {
                anchors { left: parent.left; leftMargin: 28; right: nextArrow.left; rightMargin: 20; verticalCenter: parent.verticalCenter }
                spacing: 6
                Label { width: parent.width; elide: Text.ElideRight; text: root.nextNote; font.weight: Font.Bold }
                Label {
                    width: parent.width; elide: Text.ElideRight
                    font.pixelSize: 38; font.weight: Font.DemiBold
                    text: root.nextClass ? [root.nextClass.title, L.prettySubject(root.nextClass.subject),
                                            root.nextClass.lesson !== null ? root.nextClass.lesson + ". óra" : "",
                                            root.nextClass.room].filter(function(x) { return x; }).join(" · ") : ""
                }
            }
            Label {
                id: nextArrow
                anchors { right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter }
                text: "›"; font.pixelSize: 56
            }
        }
        Pager {
            anchors { left: parent.left; right: parent.right; top: nextCard.bottom; bottom: parent.bottom }
            visible: root.view === "timetable"
            items: root.timetableRows()
            rowHeight: 150
            perPage: Math.max(1, Math.floor((height - Theme.buttonHeight - Theme.gap) / rowHeight))
            delegate: Item {
                Label {
                    visible: row.day !== undefined
                    anchors.bottom: parent.bottom; anchors.bottomMargin: 18
                    text: row.day !== undefined ? root.dayLabel(row.day) : ""
                    font.pixelSize: Theme.headingSize; font.weight: Font.Bold
                }
                Card {
                    visible: row.event !== undefined
                    anchors { fill: parent; bottomMargin: 16 }
                    onClicked: root.openFromTimetable(row.event)
                    Label {
                        id: time
                        x: 28; anchors.verticalCenter: parent.verticalCenter
                        width: 240
                        text: row.event ? Qt.formatTime(row.event.start, "HH:mm") + "–" + Qt.formatTime(row.event.end, "HH:mm") : ""
                        font.weight: Font.Bold
                    }
                    Column {
                        anchors { left: time.right; leftMargin: 20; right: arrow.left; rightMargin: 20; verticalCenter: parent.verticalCenter }
                        Label { width: parent.width; elide: Text.ElideRight; text: row.event ? row.event.title : ""; font.weight: Font.DemiBold }
                        Label {
                            width: parent.width; elide: Text.ElideRight
                            font.pixelSize: Theme.smallSize
                            text: row.event ? [L.prettySubject(row.event.subject),
                                               row.event.lesson !== null ? row.event.lesson + ". óra" : "",
                                               row.event.room].filter(function(x) { return x; }).join(" · ") : ""
                        }
                    }
                    Label {
                        id: arrow
                        anchors { right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter }
                        text: "›"; font.pixelSize: 56
                    }
                }
            }
            Label {
                visible: root.days.length === 0 && root.timetableLoaded !== null
                text: "A következő három hétben nincs órád."
            }
        }

        // ----- Curriculum browser -----
        Item {
            anchors.fill: parent
            visible: root.view === "browse"

            Row {
                id: crumbs
                spacing: 24
                height: Theme.buttonHeight
                PillButton {
                    visible: root.levels.length > 1
                    label: "‹ Vissza"; onClicked: root.back()
                }
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    width: content.width - 260
                    elide: Text.ElideLeft
                    text: root.levels.map(function(l) { return l.title; }).join(" › ")
                    font.pixelSize: Theme.headingSize; font.weight: Font.Bold
                }
            }
            Pager {
                anchors { left: parent.left; right: parent.right; top: crumbs.bottom; topMargin: Theme.gap; bottom: parent.bottom }
                items: root.levels.length ? root.levels[root.levels.length - 1].items : []
                rowHeight: 140
                perPage: Math.max(1, Math.floor((height - Theme.buttonHeight - Theme.gap) / rowHeight))
                delegate: Card {
                    anchors { fill: parent; bottomMargin: 16 }
                    onClicked: row.action()
                    Column {
                        anchors { left: parent.left; leftMargin: 28; right: parent.right; rightMargin: 90; verticalCenter: parent.verticalCenter }
                        Label { width: parent.width; elide: Text.ElideRight; text: row.label; font.weight: Font.DemiBold }
                        Label { visible: row.sub !== ""; text: row.sub; font.pixelSize: Theme.smallSize }
                    }
                    Label { anchors { right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter } text: "›"; font.pixelSize: 56 }
                }
            }
            PillButton {
                anchors { left: parent.left; bottom: parent.bottom }
                label: store.token !== "" ? "Kilépés" : "Belépés"
                onClicked: store.token !== "" ? root.logout() : root.showLogin("")
            }
        }

        // ----- Lesson plan -----
        Item {
            anchors.fill: parent
            visible: root.view === "lesson"

            Column {
                id: lessonHead
                width: parent.width
                Label { width: parent.width; elide: Text.ElideRight; text: root.courseLabel; font.pixelSize: Theme.smallSize }
                Label { width: parent.width; elide: Text.ElideRight; text: root.lessonTitle; font.pixelSize: Theme.headingSize; font.weight: Font.Bold }
                Label {
                    visible: root.totalMinutes > 0
                    text: "Összesen " + root.totalMinutes + " perc · " + root.sections.length + " lépés"
                    font.pixelSize: Theme.smallSize
                }
            }
            PageView {
                id: lessonPage
                anchors { left: parent.left; right: parent.right; top: lessonHead.bottom; topMargin: Theme.gap; bottom: parent.bottom }
                toolbar: [
                    PillButton { label: "‹ Vissza"; onClicked: root.back() },
                    PillButton { label: "Előző óra"; onClicked: root.stepLesson(-1) },
                    PillButton { label: "Következő óra"; onClicked: root.stepLesson(1) }
                ]
                Repeater {
                    model: root.sections
                    Column {
                        width: lessonPage.width
                        spacing: 10
                        Rectangle { width: parent.width; height: Theme.line; color: Theme.ink }
                        Label {
                            width: parent.width
                            wrapMode: Text.WordWrap
                            // "30 perc (10–40.)": how long, and from which minute of the class to which.
                            text: (index + 1) + ". " + (modelData.title || "Lépés") + (modelData.minutes
                                ? "  ·  " + modelData.minutes + " perc (" + root.minutesBefore(index) + "–"
                                  + (root.minutesBefore(index) + modelData.minutes) + ".)" : "")
                            font.pixelSize: 38; font.weight: Font.Bold
                        }
                        Label {
                            width: parent.width
                            visible: modelData.html !== ""
                            textFormat: Text.RichText
                            wrapMode: Text.Wrap
                            text: modelData.html
                            onLinkActivated: function(link) { root.status = "Link (a tableten nem nyitható meg): " + link; }
                        }
                    }
                }
            }
        }
    }

    LoginPage {
        anchors { fill: parent; margins: Theme.margin }
        visible: root.view === "login"
        message: root.loginMessage
        busy: root.loginBusy
        username: store.username
        remember: store.remember
        onSubmit: function(username, password, remember) { root.submitLogin(username, password, remember); }
        onCancel: root.cancelLogin()
    }
}
