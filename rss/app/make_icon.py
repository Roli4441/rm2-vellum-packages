"""Draw icon.png (256x256): a folded newspaper with a headline and columns."""

import pathlib

from PySide6.QtCore import QRectF, Qt
from PySide6.QtGui import QColor, QGuiApplication, QImage, QPainter, QPen

SIZE = 256
STROKE = 14

app = QGuiApplication([])
img = QImage(SIZE, SIZE, QImage.Format_ARGB32)
img.fill(QColor("white"))
p = QPainter(img)
p.setRenderHint(QPainter.Antialiasing)
p.setPen(QPen(QColor("black"), STROKE, Qt.SolidLine, Qt.RoundCap, Qt.RoundJoin))

p.drawRoundedRect(QRectF(36, 40, 184, 176), 22, 22)
p.setBrush(QColor("black"))
p.drawRoundedRect(QRectF(64, 70, 128, 26), 8, 8)      # headline
p.setBrush(Qt.NoBrush)
for y in (124, 152, 180):                              # two columns of text
    p.drawLine(66, y, 116, y)
    p.drawLine(142, y, 190, y)
p.end()

out = pathlib.Path(__file__).with_name("icon.png")
img.save(str(out))
print(f"saved {out}")
