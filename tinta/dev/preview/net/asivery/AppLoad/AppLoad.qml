import QtQuick

// Stand-in for AppLoad's endpoint: replays dev/preview/state.json once.
Item {
    property string applicationID
    signal messageReceived(int type, string contents)
    function sendMessage(type, contents) {}
    function terminate() {}

    Component.onCompleted: {
        const xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl("../../../state.json"), false)
        xhr.send()
        messageReceived(100, xhr.responseText)
    }
}
