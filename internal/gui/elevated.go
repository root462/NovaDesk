package gui

import "fmt"

// elevatedNotice is what a launch says when the novadesk already running on
// its config runs as administrator (elevated_windows.go): Windows keeps a
// program that isn't elevated from handing its launch to that one, so the launch
// would end with nothing shown (柒拾 on Discord). It names the tray
// menu's own Quit item, in the reader's language.
func elevatedNotice(lang string) (title, body string) {
	t, ok := elevatedWords[lang]
	if !ok {
		lang = "en"
		t = elevatedWords[lang]
	}
	return t[0], fmt.Sprintf(t[1], trayText(lang, "Quit novadesk"))
}

var elevatedWords = map[string][2]string{
	"en": {"novadesk is running as administrator",
		"novadesk is already running as administrator, so Windows won't let it be opened from here.\r\n\r\n" +
			"Right-click the novadesk icon in the taskbar's notification area, choose \"%s\", then open novadesk again. " +
			"It doesn't need to run as administrator."},
	"zh": {"novadesk 正以管理员身份运行",
		"已经有一个 novadesk 以管理员身份在运行，Windows 不允许从这里打开它。\r\n\r\n" +
			"请右键点击任务栏通知区域里的 novadesk 图标，选「%s」，然后再打开 novadesk。" +
			"novadesk 不需要以管理员身份运行。"},
	"zh-TW": {"novadesk 正以系統管理員身分執行",
		"已經有一個 novadesk 以系統管理員身分在執行，Windows 不允許從這裡開啟它。\r\n\r\n" +
			"請在工作列通知區域的 novadesk 圖示上按右鍵，選「%s」，然後再開啟 novadesk。" +
			"novadesk 不需要以系統管理員身分執行。"},
	"ja": {"novadesk は管理者として実行中です",
		"novadesk はすでに管理者として実行されているため、Windows はここから開くことを許可しません。\r\n\r\n" +
			"タスクバーの通知領域にある novadesk のアイコンを右クリックして「%s」を選び、もう一度 novadesk を開いてください。" +
			"novadesk を管理者として実行する必要はありません。"},
	"de": {"novadesk läuft als Administrator",
		"novadesk läuft bereits als Administrator, deshalb lässt Windows es von hier aus nicht öffnen.\r\n\r\n" +
			"Klicke im Infobereich der Taskleiste mit der rechten Maustaste auf das novadesk-Symbol, wähle „%s“ und öffne novadesk dann erneut. " +
			"novadesk muss nicht als Administrator laufen."},
}
