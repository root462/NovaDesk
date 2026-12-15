import QtQuick
import Quickshell
import qs.Commons
import qs.Ui

// novadesk's icon in Omarchy's bar, put there by novadesk (Settings → Bar icon).
// A click drops down its panel under the bar, where the click was; a right
// click opens its window. novadesk is started if it isn't running.
BarWidget {
  id: root
  moduleName: "cn.careke.novadesk"

  // written in by novadesk when it puts the widget here
  readonly property string novadesk: "__NOVADESK__"

  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  BarIconButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: String.fromCodePoint(0xf15c6) // nf-md-bird
    tooltipText: "novadesk"
    onPressed: function(b) {
      Quickshell.execDetached(b === Qt.RightButton ? [root.novadesk, "app"] : [root.novadesk, "panel"])
    }
  }
}
