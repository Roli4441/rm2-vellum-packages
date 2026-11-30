import QtQuick 2.15
import QtCore
import "Theme.js" as Theme
import "Cache.js" as Cache

// Root of an AppLoad screen: white paper, the Outfit fonts, AppLoad's close/unloading,
// and the file behind Cache.js.
Rectangle {
    anchors.fill: parent
    color: Theme.paper

    signal close
    function unloading() {}

    FontLoader { source: "fonts/Outfit-Regular.ttf" }
    FontLoader { source: "fonts/Outfit-SemiBold.ttf" }
    FontLoader { source: "fonts/Outfit-Bold.ttf" }

    Settings {
        id: cacheFile
        location: StandardPaths.writableLocation(StandardPaths.GenericDataLocation) + "/rm2-apps/cache.ini"
    }
    // A binding, not Component.onCompleted: bindings run while the screen is created,
    // so the cache is there before the app's own onCompleted asks it for data.
    readonly property bool cacheAttached: Cache.attach(cacheFile)
    Component.onDestruction: Cache.detach(cacheFile)
    // Written to disk now and then, not only when the app closes.
    Timer { interval: 5000; repeat: true; running: true; onTriggered: cacheFile.sync() }
}
