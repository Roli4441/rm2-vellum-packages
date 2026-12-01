import QtQuick 2.5
import net.asivery.AppLoad 1.0

// Tinta's look in e-ink terms: Outfit, the ink stroke, rounded cards. Black on
// white, no animation, paging instead of scrolling, since every moving pixel
// ghosts here.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    // Closing the app only unloads this page; the backend keeps running and
    // greets the next frontend (AppLoad reuses a running backend). Calling
    // endpoint.terminate() here crashed xochitl now and then: AppLoad's socket
    // thread then tears the app down a second time, off the GUI thread, racing
    // the main thread over the same socket map and QML objects (SIGSEGV or
    // "double free or corruption", and systemd restarts the whole UI).
    function unloading() {}

    readonly property int msgRefresh: 1
    readonly property int msgLogin: 2
    readonly property int msgLogout: 4
    readonly property int msgState: 100
    readonly property var tabs: ["Ma", "Órarend", "Jegyek", "Mulasztás", "Teendők"]

    property string status: "syncing"
    property string errorText: ""
    property var viewData: null
    property int tab: 0
    property string openSubject: "" // a subject's grades on the Jegyek tab
    property var lesson: null // { lesson, day } opened from Ma or Órarend
    property int accountStep: 0 // 0: closed, 1: account page, 2: asking for confirmation
    readonly property bool showLogin: status === "logged_out" || status === "logging_in" || status === "login_expired"

    // AppLoad greets the backend while this file is still loading, so its first
    // answer can arrive before onMessageReceived is connected and get lost.
    Component.onCompleted: endpoint.sendMessage(msgRefresh, "")

    FontLoader { source: "fonts/Outfit-Regular.ttf" }
    FontLoader { source: "fonts/Outfit-SemiBold.ttf" }
    FontLoader { source: "fonts/Outfit-Bold.ttf" }

    AppLoad {
        id: endpoint
        applicationID: "hu.pacuka.tinta"
        onMessageReceived: (type, contents) => {
            if (type !== root.msgState)
                return
            const state = JSON.parse(contents)
            root.status = state.status
            root.errorText = state.error || ""
            if (state.view)
                root.viewData = state.view
            if (state.status === "logged_out") {
                root.viewData = null
                root.accountStep = 0
            }
        }
    }

    Item {
        id: header
        anchors { left: parent.left; right: parent.right; top: parent.top; margins: 56 }
        height: 190

        Row {
            id: title
            spacing: 24
            // The only way to the account page, so a stray tap on a tab or
            // a button can never reach logging out.
            Image {
                source: "img/logo.png"
                width: 88; height: 88
                MouseArea {
                    anchors { fill: parent; margins: -16 }
                    enabled: root.viewData !== null && !root.showLogin
                    onClicked: root.accountStep = 1
                }
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: root.showLogin ? "Belépés" : root.accountStep > 0 ? "Fiók" : root.lesson ? "Óra" : root.tabs[root.tab]
                font.pixelSize: 76
                font.weight: Font.Bold
            }
        }
        PillButton {
            anchors { right: parent.right; top: parent.top }
            width: 240; height: 88
            visible: !root.showLogin && root.accountStep === 0
            label: root.status === "syncing" ? "Frissítés..." : "Frissítés"
            onClicked: if (root.status !== "syncing") endpoint.sendMessage(root.msgRefresh, "")
        }
        InkStroke {
            id: stroke
            anchors { left: parent.left; top: title.bottom; topMargin: 20 }
            width: parent.width * 0.58
        }
        Label {
            anchors { left: parent.left; right: parent.right; top: stroke.bottom; topMargin: 14 }
            elide: Text.ElideRight
            text: root.errorText !== "" ? root.errorText
                : root.viewData ? root.viewData.student.name + " · frissítve: " + root.viewData.updatedAt.substring(11) : ""
            font.pixelSize: 30
        }
    }

    Item {
        id: content
        // The login's keyboard takes the tab bar's place.
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: root.showLogin ? parent.bottom : tabBar.top }
        anchors { leftMargin: 56; rightMargin: 56; topMargin: 44; bottomMargin: 32 }

        LoginPage {
            anchors.fill: parent
            visible: root.showLogin
            expired: root.status === "login_expired"
            busy: root.status === "logging_in"
            onSubmit: (institute, username, password) => endpoint.sendMessage(root.msgLogin,
                JSON.stringify({ institute: institute, username: username, password: password }))
        }
        AccountPage {
            anchors.fill: parent
            visible: root.accountStep > 0 && !root.showLogin
            viewData: root.viewData
            confirming: root.accountStep === 2
            onBack: root.accountStep = 0
            onAsk: root.accountStep = 2
            onKeep: root.accountStep = 1
            onLogout: endpoint.sendMessage(root.msgLogout, "")
        }
        LessonPage {
            anchors.fill: parent
            visible: root.lesson !== null && !root.showLogin && root.accountStep === 0
            lesson: root.lesson ? root.lesson.lesson : ({})
            day: root.lesson ? root.lesson.day : ({})
            onBack: root.lesson = null
        }
        // Created only once data exists, so the pages never see a null view.
        Loader {
            anchors.fill: parent
            active: root.viewData !== null
            visible: !root.showLogin && root.accountStep === 0 && root.lesson === null
            sourceComponent: Item {
                TodayPage {
                    anchors.fill: parent
                    viewData: root.viewData
                    visible: root.tab === 0
                    onOpenLesson: (lesson, day) => root.lesson = { lesson: lesson, day: day }
                }
                WeekPage {
                    anchors.fill: parent
                    viewData: root.viewData
                    visible: root.tab === 1
                    onOpenLesson: (lesson, day) => root.lesson = { lesson: lesson, day: day }
                }
                GradesPage {
                    anchors.fill: parent
                    viewData: root.viewData
                    visible: root.tab === 2
                    openSubject: root.openSubject
                    onOpen: name => root.openSubject = name
                }
                AbsencesPage { anchors.fill: parent; viewData: root.viewData; visible: root.tab === 3 }
                TasksPage { anchors.fill: parent; viewData: root.viewData; visible: root.tab === 4 }
            }
        }
    }

    Row {
        id: tabBar
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 40 }
        height: 104
        spacing: 12
        visible: !root.showLogin
        Repeater {
            model: root.tabs
            PillButton {
                width: (tabBar.width - (root.tabs.length - 1) * tabBar.spacing) / root.tabs.length
                height: tabBar.height
                fontSize: 34
                label: modelData
                selected: root.accountStep === 0 && index === root.tab
                onClicked: {
                    root.accountStep = 0
                    root.openSubject = ""
                    root.lesson = null
                    root.tab = index
                }
            }
        }
    }
}
