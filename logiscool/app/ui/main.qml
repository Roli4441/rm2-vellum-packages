import QtQuick 2.15
import QtCore
import "logiscool.js" as L

// AppLoad frontend: the trainer's Logiscool timetable (dashboard ICS feed) and
// the MyLogiscool teaching material (lesson plans). No backend: the tablet
// talks to Logiscool itself. ICS_URL is filled in by build.py.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    property string icsUrl: "@ICS_URL@"
    // Overridable for dev/test_app.qml, which runs the app against dev/mock_logiscool.py.
    property string envConfigUrl: L.envConfigUrl
    property string configDir: "file:///home/root/.config"

    // Kept between runs. The password is only stored when the user ticks "remember".
    Settings {
        id: store
        location: root.configDir + "/logiscool-app.ini"
        property string token: ""
        property string username: ""
        property string password: ""
        property bool remember: true
    }

    // What was last downloaded, shown when there is no wifi or while refreshing.
    // (No LocalStorage: the tablet's Qt has no SQLite driver.)
    Settings {
        id: cache
        location: root.configDir + "/logiscool-cache.ini"
        property string ics: ""
        property string icsTime: ""
        property string curricula: ""
        property string lessonLists: "{}"   // courseTypeId -> lessons
        property string lessons: "{}"       // "courseTypeId/index" -> {title, sections, time}
    }

    function cacheGet(name, key) {
        try { return JSON.parse(cache[name])[key]; } catch (e) { return undefined; }
    }
    function cachePut(name, key, value, keep) {
        var map = {};
        try { map = JSON.parse(cache[name]); } catch (e) {}
        map[key] = value;
        var keys = Object.keys(map);
        if (keep && keys.length > keep) {
            keys.sort(function(a, b) { return (map[a].time || 0) - (map[b].time || 0); });
            for (var i = 0; i < keys.length - keep; i++) delete map[keys[i]];
        }
        cache[name] = JSON.stringify(map);
    }
    function savedAt(ms) { return Qt.formatDateTime(new Date(+ms), "MM.dd. HH:mm"); }

    property string view: icsUrl !== "" ? "timetable" : "browse"   // timetable | browse | lesson | login
    property string lastView: view
    property string status: ""
    property var env: null

    property var days: []
    property var timetableLoaded: null

    // Browse levels: [{title, items: [{label, sub, action}]}]; the last is shown.
    property var levels: []
    property var curricula: null

    // The open lesson.
    property string courseTypeId: ""
    property string courseLabel: ""
    property var lessonList: []        // from /course-types/<id>/lessons, for prev/next
    property int lessonIndex: 0
    property string lessonTitle: ""
    property var sections: []

    property string openingKey: ""     // the lesson being opened
    property var afterLogin: null       // what to run once logged in
    property string loginMessage: ""
    property bool loginBusy: false

    // ---------- Network ----------

    // One XHR with a timeout; done(xhr) is called once, xhr.status 0 on failure.
    // onHeaders(xhr) may look at the headers but must not stop the request:
    // abort() inside onreadystatechange crashes Qt (and with it xochitl).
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
            finished = true;      // whatever abort() reports now is ignored
            xhr.abort();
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
            if (!env.clientSecret) { done("nem sikerült letölteni a MyLogiscool beállításait"); return; }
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
    // and then repeats the call.
    function api(path, done, retried) {
        if (store.token === "") {
            if (retried) done(null, { status: 401 });
            else needLogin("", function() { api(path, done, true); });
            return;
        }
        withEnv(function() {
            var url = env.apiUrl + path + (path.indexOf("?") >= 0 ? "&" : "?") + "access_token=" + encodeURIComponent(store.token);
            request("GET", url, null, function(xhr) {
                if (xhr.status === 200) {
                    var data;
                    try { data = JSON.parse(xhr.responseText); } catch (e) { fail("érthetetlen válasz: " + path); return; }
                    done(data, xhr);
                } else if ((xhr.status === 401 || xhr.status === 403) && !retried) {
                    store.token = "";
                    needLogin("Lejárt a Logiscool belépés, lépj be újra.", function() { api(path, done, true); });
                } else done(null, xhr);
            });
        });
    }

    function needLogin(message, then) {
        afterLogin = then;
        if (store.remember && store.username !== "" && store.password !== "") {
            status = "Újra belépés…";
            login(store.username, store.password, function(err) {
                if (err === "") { status = ""; runAfterLogin(); }
                else showLogin(err);
            });
        } else showLogin(message);
    }

    function showLogin(message) {
        loginMessage = message;
        loginBusy = false;
        if (view !== "login") lastView = view;
        view = "login";
    }

    function runAfterLogin() {
        var then = afterLogin;
        afterLogin = null;
        if (then) then();
    }

    function submitLogin(username, password, remember) {
        loginBusy = true;
        login(username, password, function(err) {
            loginBusy = false;
            if (err !== "") { loginMessage = err; return; }
            store.username = username;
            store.remember = remember;
            store.password = remember ? password : "";
            view = lastView === "login" ? "browse" : lastView;
            status = "";
            runAfterLogin();
            if (cache.ics !== "") prefetch(L.parseIcs(cache.ics));
        });
    }

    function logout() {
        store.token = "";
        store.password = "";
        afterLogin = null;
        status = "Kiléptél. A jelszót is elfelejtettem.";
    }

    // ---------- Timetable ----------

    function showIcs(text) {
        var events = L.parseIcs(text);
        days = L.upcomingDays(events, new Date(), 21);
        timetableLoaded = new Date();
        return events;
    }

    function loadTimetable() {
        if (icsUrl === "") return;
        if (cache.ics !== "" && !timetableLoaded) showIcs(cache.ics);
        status = "Órarend frissítése…";
        request("GET", icsUrl, null, function(xhr) {
            if (xhr.status !== 200) {
                if (cache.ics !== "") status = "Nincs kapcsolat, a " + savedAt(cache.icsTime) + "-kor mentett órarend látszik.";
                else fail(netError(xhr, "az órarend"));
                return;
            }
            cache.ics = xhr.responseText;
            cache.icsTime = String(Date.now());
            prefetch(showIcs(xhr.responseText));
            status = "Órarend frissítve " + Qt.formatTime(timetableLoaded, "HH:mm");
        });
    }

    // The plans of the next week's classes, so they open without wifi too.
    function prefetch(events) {
        if (store.token === "") return;
        var now = new Date(), until = new Date(Date.now() + 8 * 86400000), seen = {};
        events.forEach(function(e) {
            var key = e.courseTypeId + "/" + e.lesson;
            if (!e.courseTypeId || e.lesson === null || e.end < now || e.start > until || seen[key]) return;
            seen[key] = true;
            fetchLesson(e.courseTypeId, e.lesson, function() {}, true);
        });
    }

    // ---------- Curriculum ----------

    // The saved list is used unless `force` (the Frissítés button).
    function openBrowse(force) {
        view = "browse";
        if (curricula && !force) { if (!levels.length) showCurricula(); return; }
        if (!force && cache.curricula !== "") {
            try { curricula = JSON.parse(cache.curricula); showCurricula(); return; } catch (e) {}
        }
        status = "Tananyag betöltése…";
        function got(list) {
            curricula = list;
            cache.curricula = JSON.stringify(list);
            levels = [];
            showCurricula();
        }
        function failed(xhr, what) {
            if (cache.curricula !== "") {
                curricula = JSON.parse(cache.curricula);
                if (!levels.length) showCurricula();
                status = "Nincs kapcsolat, a mentett tananyaglista látszik.";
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
        loadLessonList(id, function(list) {
            status = list.length ? "" : "Ehhez a kurzushoz nincs közzétett óra.";
            pushLevel(label, list.map(function(l) {
                return { label: l.title, sub: "", action: function() { openLesson(id, label, l.index); } };
            }));
        });
    }

    function loadLessonList(id, done) {
        if (courseTypeId === id && lessonList.length) { done(lessonList); return; }
        api("/course-types/" + id + "/lessons?published=true", function(list, xhr) {
            var lessons = list ? L.lessonsOf(list) : cacheGet("lessonLists", id);
            if (!lessons) { fail(netError(xhr, "az óralista")); return; }
            if (list) cachePut("lessonLists", id, lessons);
            else status = "Nincs kapcsolat, a mentett óralista látszik.";
            courseTypeId = id;
            lessonList = lessons;
            done(lessonList);
        });
    }

    function pushLevel(title, items) {
        levels = levels.concat([{ title: title, items: items }]);
        list.positionViewAtBeginning();
    }

    function back() {
        if (view === "lesson") { view = levels.length ? "browse" : lastView; return; }
        if (levels.length > 1) levels = levels.slice(0, -1);
    }

    // Lesson `index` of a course type: lesson metadata, then its timesheet
    // (the plan itself). done(plan) or done(null, error); every plan is saved.
    // quiet: no login page if the token is gone (background prefetch).
    function fetchLesson(id, index, done, quiet) {
        api("/course-types/" + id + "/lessons/" + index, function(lesson, xhr) {
            if (!lesson || !lesson.timesheet) { done(null, lesson ? "ennek az órának nincs óravázlata" : netError(xhr, "az óra")); return; }
            api("/files/" + lesson.timesheet + "/data", function(ts, xhr2) {
                if (!ts) { done(null, netError(xhr2, "az óravázlat")); return; }
                var name = lesson.title || lesson.name || "";
                var plan = { title: index + ". óra" + (name ? ": " + name : ""), sections: L.lessonSections(ts), time: Date.now() };
                cachePut("lessons", id + "/" + index, plan, 80);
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
        lessonPage.contentY = 0;
    }

    // A saved plan shows at once; the fresh one replaces it when it arrives.
    function openLesson(id, label, index) {
        courseLabel = label;
        openingKey = id + "/" + index;
        var saved = cacheGet("lessons", openingKey);
        if (saved) showLesson(id, index, saved);
        status = saved ? "Mentett óravázlat (" + savedAt(saved.time) + "), frissítés…" : "Óra betöltése…";
        fetchLesson(id, index, function(plan, err) {
            if (openingKey !== id + "/" + index) return;   // another lesson was opened meanwhile
            if (plan) {
                showLesson(id, index, plan);
                status = plan.sections.length ? "" : "Az óravázlat üres.";
            } else if (saved) status = "Nincs kapcsolat, a " + savedAt(saved.time) + "-kor mentett óravázlat látszik.";
            else { fail(err); return; }
            if (!lessonList.length || courseTypeId !== id) loadLessonList(id, function() {});
        });
    }

    function stepLesson(delta) {
        for (var i = 0; i < lessonList.length; i++)
            if (lessonList[i].index === lessonIndex && lessonList[i + delta]) {
                openLesson(courseTypeId, courseLabel, lessonList[i + delta].index);
                return;
            }
    }

    // A class from the timetable straight to its lesson plan.
    function openFromTimetable(e) {
        if (!e.courseTypeId || e.lesson === null) { status = "Ehhez az alkalomhoz nincs tananyag megadva."; return; }
        lessonList = [];
        courseTypeId = "";
        openLesson(e.courseTypeId, e.title + " · " + L.prettySubject(e.subject), e.lesson);
    }

    Component.onCompleted: {
        if (icsUrl !== "") loadTimetable(); else openBrowse();
    }

    // The timetable refreshes itself while the app stays open.
    Timer { interval: 30 * 60 * 1000; repeat: true; running: root.icsUrl !== ""; onTriggered: root.loadTimetable() }

    // ---------- Toolbar ----------

    Rectangle {
        id: bar
        anchors { left: parent.left; right: parent.right; top: parent.top }
        height: 120
        visible: root.view !== "login"

        Row {
            anchors { left: parent.left; leftMargin: 30; verticalCenter: parent.verticalCenter }
            spacing: 16
            PillButton {
                visible: root.icsUrl !== ""
                width: 230; height: 80; fontSize: 32
                label: "Órarend"; selected: root.view === "timetable"
                onClicked: { root.view = "timetable"; root.status = ""; }
            }
            PillButton {
                width: 230; height: 80; fontSize: 32
                label: "Tananyag"; selected: root.view === "browse" || root.view === "lesson"
                onClicked: root.openBrowse()
            }
        }
        Row {
            anchors { right: parent.right; rightMargin: 30; verticalCenter: parent.verticalCenter }
            spacing: 16
            PillButton {
                width: 210; height: 80; fontSize: 30
                label: "Frissítés"
                onClicked: {
                    if (root.view === "timetable") root.loadTimetable();
                    else if (root.view === "lesson") root.openLesson(root.courseTypeId, root.courseLabel, root.lessonIndex);
                    else root.openBrowse(true);
                }
            }
            PillButton {
                width: 200; height: 80; fontSize: 30
                label: store.token !== "" ? "Kilépés" : "Belépés"
                onClicked: store.token !== "" ? root.logout() : root.showLogin("")
            }
            PillButton {
                width: 160; height: 80; fontSize: 30
                label: "Bezár"; onClicked: root.close()
            }
        }
        Rectangle { anchors { left: parent.left; right: parent.right; bottom: parent.bottom } height: 3; color: "black" }
    }

    Item {
        id: content
        anchors { left: parent.left; right: parent.right; top: bar.bottom; bottom: statusBar.top; margins: 30 }
        visible: root.view !== "login"

        // ----- Timetable -----
        ListView {
            id: timetable
            anchors.fill: parent
            visible: root.view === "timetable"
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: root.days
            spacing: 24
            delegate: Column {
                width: timetable.width
                spacing: 8
                Label {
                    text: {
                        var d = modelData.date, today = new Date();
                        var t = new Date(today.getFullYear(), today.getMonth(), today.getDate());
                        var diff = Math.round((d - t) / 86400000);
                        var name = diff === 0 ? "Ma" : diff === 1 ? "Holnap" : Qt.locale("hu_HU").dayName(d.getDay());
                        return name.charAt(0).toUpperCase() + name.slice(1) + ", " + Qt.locale("hu_HU").toString(d, "MMMM d.");
                    }
                    font.pixelSize: 38; font.bold: true
                }
                Repeater {
                    model: modelData.events
                    Rectangle {
                        width: timetable.width
                        height: row.height + 30
                        radius: 16
                        border { width: 3; color: "black" }
                        Row {
                            id: row
                            x: 24; y: 15
                            spacing: 30
                            Label {
                                width: 230
                                text: Qt.formatTime(modelData.start, "HH:mm") + "–" + Qt.formatTime(modelData.end, "HH:mm")
                                font.pixelSize: 34; font.bold: true
                            }
                            Column {
                                width: timetable.width - 330
                                Label { width: parent.width; text: modelData.title; font.pixelSize: 34; elide: Text.ElideRight }
                                Label {
                                    width: parent.width; wrapMode: Text.WordWrap; color: "#333"
                                    font.pixelSize: 28
                                    text: [L.prettySubject(modelData.subject),
                                           modelData.lesson !== null ? modelData.lesson + ". óra" : "",
                                           modelData.room].filter(function(x) { return x; }).join(" · ")
                                }
                            }
                        }
                        Label {
                            anchors { right: parent.right; rightMargin: 24; verticalCenter: parent.verticalCenter }
                            visible: modelData.courseTypeId !== "" && modelData.lesson !== null
                            text: "›"; font.pixelSize: 60
                        }
                        MouseArea { anchors.fill: parent; onClicked: root.openFromTimetable(modelData) }
                    }
                }
            }
            Label {
                visible: root.days.length === 0 && root.timetableLoaded !== null
                text: "A következő három hétben nincs órád."
                font.pixelSize: 34
            }
        }

        // ----- Curriculum browser -----
        Item {
            anchors.fill: parent
            visible: root.view === "browse"

            Row {
                id: crumbs
                spacing: 24
                height: 90
                PillButton {
                    visible: root.levels.length > 1
                    width: 180; height: 80; fontSize: 32
                    label: "‹ Vissza"; onClicked: root.back()
                }
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    width: content.width - 220
                    elide: Text.ElideLeft
                    text: root.levels.map(function(l) { return l.title; }).join(" › ")
                    font.pixelSize: 34; font.bold: true
                }
            }
            ListView {
                id: list
                anchors { left: parent.left; right: parent.right; top: crumbs.bottom; topMargin: 16; bottom: parent.bottom }
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                spacing: 14
                model: root.levels.length ? root.levels[root.levels.length - 1].items : []
                delegate: Rectangle {
                    width: list.width
                    height: col.height + 34
                    radius: 16
                    border { width: 3; color: "black" }
                    Column {
                        id: col
                        x: 24; y: 17
                        width: parent.width - 100
                        Label { width: parent.width; text: modelData.label; font.pixelSize: 34; wrapMode: Text.WordWrap }
                        Label { visible: modelData.sub !== ""; text: modelData.sub; font.pixelSize: 26; color: "#333" }
                    }
                    Label { anchors { right: parent.right; rightMargin: 24; verticalCenter: parent.verticalCenter } text: "›"; font.pixelSize: 60 }
                    MouseArea { anchors.fill: parent; onClicked: modelData.action() }
                }
            }
        }

        // ----- Lesson plan -----
        Item {
            anchors.fill: parent
            visible: root.view === "lesson"

            Item {
                id: lessonHead
                width: parent.width
                height: 180
                PillButton {
                    id: backButton
                    width: 180; height: 80; fontSize: 32
                    label: "‹ Vissza"; onClicked: root.back()
                }
                Row {
                    anchors.right: parent.right
                    spacing: 16
                    PillButton { width: 200; height: 80; fontSize: 30; label: "‹ Előző"; onClicked: root.stepLesson(-1) }
                    PillButton { width: 240; height: 80; fontSize: 30; label: "Következő ›"; onClicked: root.stepLesson(1) }
                }
                Column {
                    anchors { left: parent.left; right: parent.right; top: backButton.bottom; topMargin: 10 }
                    Label { width: parent.width; text: root.courseLabel; font.pixelSize: 26; color: "#333"; elide: Text.ElideRight }
                    Label { width: parent.width; text: root.lessonTitle; font.pixelSize: 40; font.bold: true; elide: Text.ElideRight }
                }
            }
            Flickable {
                id: lessonPage
                anchors { left: parent.left; right: parent.right; top: lessonHead.bottom; bottom: pager.top; bottomMargin: 10 }
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                contentHeight: lessonColumn.height
                Column {
                    id: lessonColumn
                    width: lessonPage.width
                    spacing: 30
                    Repeater {
                        model: root.sections
                        Column {
                            width: lessonColumn.width
                            spacing: 10
                            Rectangle { width: parent.width; height: 3; color: "black" }
                            Label {
                                width: parent.width
                                wrapMode: Text.WordWrap
                                text: (index + 1) + ". " + (modelData.title || "Lépés") + (modelData.minutes ? "  ·  " + modelData.minutes + " perc" : "")
                                font.pixelSize: 36; font.bold: true
                            }
                            Text {
                                width: parent.width
                                visible: modelData.html !== ""
                                textFormat: Text.RichText
                                wrapMode: Text.Wrap
                                text: modelData.html
                                font.pixelSize: 30
                                color: "black"
                                onLinkActivated: function(link) { root.status = "Link (a tableten nem nyitható meg): " + link; }
                            }
                        }
                    }
                }
            }
            // Whole-page jumps: scrolling by finger smears on e-ink.
            Row {
                id: pager
                anchors { bottom: parent.bottom; horizontalCenter: parent.horizontalCenter }
                spacing: 30
                PillButton {
                    width: 260; height: 80; fontSize: 30; label: "▲ Lapozás"
                    onClicked: lessonPage.contentY = Math.max(0, lessonPage.contentY - lessonPage.height * 0.9)
                }
                PillButton {
                    width: 260; height: 80; fontSize: 30; label: "Lapozás ▼"
                    onClicked: lessonPage.contentY = Math.max(0, Math.min(lessonPage.contentHeight - lessonPage.height, lessonPage.contentY + lessonPage.height * 0.9))
                }
            }
        }
    }

    Rectangle {
        id: statusBar
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: root.view === "login" ? 0 : 70
        visible: root.view !== "login"
        Rectangle { width: parent.width; height: 2; color: "black" }
        Label {
            anchors { left: parent.left; leftMargin: 30; right: parent.right; rightMargin: 30; verticalCenter: parent.verticalCenter }
            text: root.status !== "" ? root.status : (store.token !== "" ? "Belépve: " + store.username : "Nem vagy belépve")
            font.pixelSize: 26; elide: Text.ElideRight
        }
    }

    LoginPage {
        anchors { fill: parent; margins: 40 }
        visible: root.view === "login"
        message: root.loginMessage
        busy: root.loginBusy
        username: store.username
        remember: store.remember
        onSubmit: function(username, password, remember) { root.submitLogin(username, password, remember); }
        onCancel: { root.afterLogin = null; root.view = root.lastView === "login" ? "timetable" : root.lastView; root.status = ""; }
    }
}
