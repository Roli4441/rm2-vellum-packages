import QtQuick 2.5
import "Theme.js" as Theme

Text {
    font.family: Theme.font
    font.pixelSize: Theme.bodySize
    color: Theme.ink
    // Names and messages come from other people: never read them as markup.
    textFormat: Text.PlainText
}
