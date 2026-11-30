import QtQuick 2.5
import "Theme.js" as Theme

// Root of an AppLoad screen: white paper, the Outfit fonts, AppLoad's close/unloading.
Rectangle {
    anchors.fill: parent
    color: Theme.paper

    signal close
    function unloading() {}

    FontLoader { source: "fonts/Outfit-Regular.ttf" }
    FontLoader { source: "fonts/Outfit-SemiBold.ttf" }
    FontLoader { source: "fonts/Outfit-Bold.ttf" }
}
