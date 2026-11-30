import QtQuick
import QtQuick.Window

// One PNG per screen at the rM2's resolution.
Window {
    width: 1404; height: 1872; visible: true
    Loader {
        id: app
        anchors.fill: parent
        source: Qt.resolvedUrl("../../ui/main.qml")
    }
    // [file name, tab, account step, open a subject, logged out, average calculator, open a lesson, next week]
    readonly property var shots: [
        ["tab0", 0, 0, false, false], ["tab1", 1, 0, false, false], ["tab2", 2, 0, false, false],
        ["tab3", 3, 0, false, false], ["tab4", 4, 0, false, false],
        ["account", 0, 1, false, false], ["account-confirm", 0, 2, false, false],
        ["subject", 2, 0, true, false], ["calculator", 2, 0, true, false, true], ["lesson", 1, 0, false, false, false, true],
        ["week-next", 1, 0, false, false, false, false, true], ["week-long", 1, 0, false, false, false, false, true, 1],
        ["login", 0, 0, false, true],
    ]
    property int step: 0
    function find(item, pred) {
        if (pred(item)) return item
        for (let i = 0; i < item.children.length; i++) {
            const hit = find(item.children[i], pred)
            if (hit) return hit
        }
        return null
    }
    Timer {
        id: ticker
        interval: 300; running: true; repeat: true
        onTriggered: {
            const shot = shots[step]
            const subjects = app.item.viewData.subjects
            app.item.tab = shot[1]
            app.item.accountStep = shot[2]
            // A subject with a half-year grade shows every kind of card.
            app.item.openSubject = shot[3] ? (subjects.find(s => s.grades.some(g => g.kind)) || subjects[0]).name : ""
            const grades = find(app.item, i => i.calculating !== undefined)
            grades.calculating = !!shot[5]
            if (shot[5])
                find(grades, i => i.extra !== undefined).extra = [{ mark: 5, weight: 200 }, { mark: 4, weight: 100 }]
            const week = find(app.item, i => i.dayIndex !== undefined)
            week.next = !!shot[7]
            if (shot[7])
                week.dayIndex = shot[8] || 0
            app.item.lesson = null
            if (shot[6]) {
                // A lesson with homework or a test shows every part of the page.
                const days = app.item.viewData.days
                let pick = { lesson: days[0].lessons[0], day: days[0] }
                days.forEach(day => day.lessons.forEach(lesson => {
                    if (lesson.homeworkGiven || lesson.homeworkDue.length || lesson.exam)
                        pick = { lesson: lesson, day: day }
                }))
                app.item.lesson = pick
            }
            if (shot[4])
                app.item.status = "logged_out"
            const last = step === shots.length - 1
            Qt.callLater(() => app.grabToImage(r => {
                r.saveToFile(Qt.application.arguments[Qt.application.arguments.length - 1] + "/" + shot[0] + ".png")
                if (last) Qt.quit()
            }))
            step++
            if (step >= shots.length) ticker.running = false
        }
    }
}
