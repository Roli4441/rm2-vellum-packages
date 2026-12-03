import QtQuick
import QtQuick.Window

// Runs the real ui/main.qml against dev/mock_logiscool.py:
//   python dev/run_test.py   (starts the mock, packs ui/ with design/ui, prints PASS/FAIL)
// Covers: timetable, login from the timetable, silent re-login after the token
// expires, a wrong password, and the saved copies when the network is gone.
Window {
    id: win
    width: 1404; height: 1872; visible: true
    property string base: "http://127.0.0.1:8977"
    property string configDir: ""   // set by run_test.py
    property int failures: 0
    property var app: loader.item

    function check(name, ok, detail) {
        print((ok ? "PASS " : "FAIL ") + name + (ok ? "" : "  (" + detail + ")"));
        if (!ok) failures++;
    }

    function get(url, done) {
        var x = new XMLHttpRequest();
        x.onreadystatechange = function() { if (x.readyState === 4) done(x); };
        x.open("GET", url); x.send();
    }

    Loader { id: loader; anchors.fill: parent }

    // [description, action, condition-to-wait-for, check]
    property var steps: [
        ["timetable loads", function() {}, function() { return app.days.length > 0; },
         function() { check("timetable", app.days[0].events[0].title === "W930TESZT #3", JSON.stringify(app.days)); }],
        ["class opens login", function() { app.openFromTimetable(app.days[0].events[0]); }, function() { return app.view === "login"; },
         function() { check("login page shown", true); }],
        ["wrong password", function() { app.submitLogin("teszt", "rossz", true); }, function() { return app.loginMessage.indexOf("Hibás") === 0; },
         function() { check("wrong password message", app.view === "login", app.loginMessage); }],
        ["login, then the class's plan", function() { app.submitLogin("teszt", "kamu", true); }, function() { return app.view === "lesson"; },
         function() {
             check("lesson title", app.lessonTitle === "2. óra: Teszt óra 2", app.lessonTitle);
             check("lesson sections", app.sections.length === 2 && app.sections[1].html.indexOf("range(3)") > 0, JSON.stringify(app.sections));
         }],
        ["next lesson", function() { app.stepLesson(1); }, function() { return app.lessonIndex === 3; },
         function() { check("step to lesson 3", app.lessonTitle === "3. óra: Teszt óra 3", app.lessonTitle); }],
        ["token expires, silent re-login", function() { get(base + "/expire", function() { app.openBrowse(true); }); },
         function() { return app.view === "browse" && app.levels.length === 1 && app.status === "" && app.curricula !== null; },
         function() { check("curricula after re-login", app.levels[0].items[0].label === "Digital Intelligence", JSON.stringify(app.levels)); }],
        ["browse down to course types", function() { app.levels[0].items[0].action(); app.levels[1].items[0].action(); },
         function() { return app.levels.length === 3; },
         function() { check("course types", app.levels[2].items.length === 2 && app.levels[2].items[0].label.indexOf("112 - Digital Intelligence") === 0, JSON.stringify(app.levels[2])); }],
        ["course type to lessons", function() { app.levels[2].items[0].action(); },
         function() { return app.levels.length === 4; },
         function() { check("lesson list", app.levels[3].items.length === 3 && app.levels[3].items[0].sub === "leírás", JSON.stringify(app.levels[3])); }],
        ["offline: timetable from cache", function() {
            app.icsUrl = "http://127.0.0.1:1/x.ics";
            app.env = { apiUrl: "http://127.0.0.1:1/api", oauthUrl: "http://127.0.0.1:1", clientId: "x", clientSecret: "x" };
            app.view = "timetable";   // under another screen the timetable's refresh keeps quiet
            app.loadTimetable();
         }, function() { return app.status.indexOf("Hiba:") === 0 && app.status.indexOf("mentett adat:") > 0; },
         function() { check("saved timetable kept", app.days.length > 0, app.status); }],
        ["offline: saved lesson", function() { app.view = "timetable"; app.openFromTimetable(app.days[0].events[0]); },
         function() { return app.status.indexOf("Hiba:") === 0 && app.status.indexOf("mentett adat:") > 0; },
         function() { check("saved lesson shown", app.view === "lesson" && app.sections.length === 2, app.status); }],
        ["offline: saved curricula", function() { app.curricula = null; app.levels = []; app.openBrowse(false); },
         function() { return app.levels.length === 1; },
         function() { check("saved curricula", app.levels[0].items.length === 1, JSON.stringify(app.levels)); }]
    ]
    property int step: -1
    property int waited: 0

    Timer {
        id: ticker
        interval: 100; repeat: true
        onTriggered: {
            if (win.step < 0 || win.step >= win.steps.length) return;
            var s = win.steps[win.step];
            if (s[2]()) {
                s[3]();
                win.next();
            } else if (++win.waited > 150) {
                win.check(s[0], false, "timed out; view=" + win.app.view + " status=" + win.app.status + " login=" + win.app.loginMessage);
                win.next();
            }
        }
    }

    function next() {
        step++;
        waited = 0;
        if (step >= steps.length) {
            print(failures === 0 ? "ALL PASSED" : failures + " FAILED");
            Qt.exit(failures === 0 ? 0 : 1);
            return;
        }
        steps[step][1]();
    }

    Component.onCompleted: {
        loader.setSource("ui/main.qml", { icsUrl: base + "/calendar.ics", envConfigUrl: base + "/env-config.js", configDir: configDir });
        step = 0;
        steps[0][1]();
        ticker.start();
    }
}
