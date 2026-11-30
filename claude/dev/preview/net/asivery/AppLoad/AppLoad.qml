import QtQuick

// Stand-in for AppLoad's endpoint: replays dev/preview/state.json, a list of
// {type, contents} messages, once.
Item {
    property string applicationID
    signal messageReceived(int type, string contents)
    property var sent: []
    function sendMessage(type, contents) { sent.push([type, contents]) }
    function terminate() {}

    Component.onCompleted: {
        const xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("../../../state.json"), false)
        xhr.send()
        for (const m of JSON.parse(xhr.responseText))
            messageReceived(m.type, JSON.stringify(m.contents))
    }
}
