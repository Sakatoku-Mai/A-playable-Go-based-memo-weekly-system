package app

import (
	_ "embed"
	"fmt"
	"image/color"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"zhoubao/internal/ai"
	"zhoubao/internal/report"
	"zhoubao/internal/store"
)

//go:embed icon.png
var iconData []byte

// fixedSizeLayout 固定子元素尺寸的布局，用于限制输入框宽度
type fixedSizeLayout struct {
	width  float32
	height float32
}

func (l *fixedSizeLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Resize(fyne.NewSize(l.width, l.height))
		o.Move(fyne.NewPos(0, 0))
	}
}

func (l *fixedSizeLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(l.width, l.height)
}

var _ fyne.Layout = (*fixedSizeLayout)(nil)

// loadIcon 从内嵌的 PNG 数据加载图标
func loadIcon() fyne.Resource {
	return fyne.NewStaticResource("icon.png", iconData)
}

// App 封装整个桌面应用
type App struct {
	fyneApp   fyne.App
	win       fyne.Window
	store     *store.Store
	reportDir string
	dataDir   string
	config    store.Config

	list              *widget.List
	notes             []store.Note
	entry             *widget.Entry
	weekdaySel        *widget.Select
	hourEntry         *widget.Entry
	minuteEntry       *widget.Entry
	emptyHint         *widget.Label
	remindCheck       *widget.Check
	remindHourEntry   *widget.Entry
	remindMinuteEntry *widget.Entry
}

// Run 启动应用，trayOnly 为 true 时仅显示系统托盘
func Run(trayOnly bool) {
	a := app.NewWithID("zhoubao")
	dir := dataDir()
	s, err := store.New(dir)
	if err != nil {
		panic(err)
	}
	cfg, err := store.LoadConfig(dir)
	if err != nil {
		panic(err)
	}

	ap := &App{
		fyneApp:   a,
		store:     s,
		reportDir: reportDir(),
		dataDir:   dir,
		config:    cfg,
	}

	// 加载并设置应用图标
	if icon := loadIcon(); icon != nil {
		a.SetIcon(icon)
	}

	ap.win = a.NewWindow("周报便签系统")
	if icon := loadIcon(); icon != nil {
		ap.win.SetIcon(icon)
	}
	ap.buildUI()
	ap.win.SetCloseIntercept(func() {
		// 点击关闭时隐藏窗口而非退出，保留托盘
		ap.win.Hide()
	})

	if trayOnly {
		ap.win.Hide()
	} else {
		ap.win.Show()
	}

	// 设置系统托盘
	ap.setupTray()

	// 启动周五自动生成周报的定时检查
	go ap.watchWeeklyReport()

	// 启动每日提醒定时检查
	go ap.watchDailyRemind()

	a.Run()
}

func (ap *App) buildUI() {
	ap.entry = widget.NewEntry()
	ap.entry.SetPlaceHolder("输入要记录的事项，回车添加...")
	ap.entry.OnSubmitted = func(content string) {
		if content == "" {
			return
		}
		if _, err := ap.store.Add(content); err != nil {
			dialog.ShowError(err, ap.win)
			return
		}
		ap.entry.SetText("")
		ap.refresh()
	}

	addBtn := widget.NewButtonWithIcon("添加", theme.ContentAddIcon(), func() {
		ap.entry.OnSubmitted(ap.entry.Text)
	})

	inputBar := container.NewBorder(nil, nil, nil, addBtn, ap.entry)

	genBtn := widget.NewButton("生成周报", func() {
		ap.generateReport()
	})

	aiBtn := widget.NewButton("AI 润色", func() {
		ap.polishLatestReport()
	})

	apiKeyBtn := widget.NewButton("API Key", func() {
		ap.showAPIKeyDialog()
	})

	openDirBtn := widget.NewButton("打开目录", func() {
		uri := storage.NewFileURI(ap.reportDir)
		u, err := url.Parse(uri.String())
		if err != nil {
			dialog.ShowError(err, ap.win)
			return
		}
		if err := ap.fyneApp.OpenURL(u); err != nil {
			dialog.ShowError(err, ap.win)
		}
	})

	// 写死按钮大小（宽 x 高），改这里的数字即可
	fixedBox := func(o fyne.CanvasObject, w, h float32) fyne.CanvasObject {
		return container.New(&fixedSizeLayout{width: w, height: h}, o)
	}

	toolbar := container.NewHBox(
		fixedBox(genBtn, 95, 40),
		fixedBox(aiBtn, 95, 40),
		fixedBox(apiKeyBtn, 95, 40),
		fixedBox(openDirBtn, 95, 40),
	)

	// 周报生成时间设置
	ap.weekdaySel = widget.NewSelect(
		[]string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"},
		func(string) {},
	)
	ap.weekdaySel.SetSelected(weekdayToLabel(ap.config.ReportWeekday))

	ap.hourEntry = widget.NewEntry()
	ap.hourEntry.SetText(fmt.Sprintf("%d", ap.config.ReportHour))
	ap.minuteEntry = widget.NewEntry()
	ap.minuteEntry.SetText(fmt.Sprintf("%02d", ap.config.ReportMinute))

	// 每日提醒时间设置
	ap.remindCheck = widget.NewCheck("每日提醒", func(bool) {})
	ap.remindCheck.SetChecked(ap.config.RemindEnabled)
	ap.remindHourEntry = widget.NewEntry()
	ap.remindHourEntry.SetText(fmt.Sprintf("%d", ap.config.RemindHour))
	ap.remindMinuteEntry = widget.NewEntry()
	ap.remindMinuteEntry.SetText(fmt.Sprintf("%02d", ap.config.RemindMinute))

	// 限制输入控件宽度，避免撑宽窗口（用固定尺寸的布局包裹）
	fixedW := func(o fyne.CanvasObject, w float32) fyne.CanvasObject {
		return container.New(&fixedSizeLayout{width: w, height: 36}, o)
	}

	saveCfgBtn := widget.NewButton("保存设置", func() {
		ap.saveConfig()
	})

	timeBar := container.NewHBox(
		widget.NewLabel("周报时间:"),
		fixedW(ap.weekdaySel, 110),
		fixedW(ap.hourEntry, 60),
		widget.NewLabel("时"),
		fixedW(ap.minuteEntry, 60),
		widget.NewLabel("分"),
	)

	remindBar := container.NewHBox(
		ap.remindCheck,
		fixedW(ap.remindHourEntry, 60),
		widget.NewLabel("时"),
		fixedW(ap.remindMinuteEntry, 60),
		widget.NewLabel("分"),
	)

	topBar := container.NewVBox(toolbar, timeBar, remindBar, saveCfgBtn)

	ap.list = widget.NewList(
		func() int { return len(ap.notes) },
		func() fyne.CanvasObject {
			check := widget.NewCheck("", nil)
			label := canvas.NewText("", color.Black)
			label.TextSize = 14
			timeLabel := canvas.NewText("", color.Black)
			timeLabel.TextSize = 11
			timeLabel.TextStyle = fyne.TextStyle{Italic: true}
			center := container.NewVBox(label, timeLabel)
			// 用 NewPadded 增加每行的上下留白，提升行高
			centerBox := container.NewPadded(center)
			del := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
			return container.NewBorder(nil, nil, check, del, centerBox)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			n := ap.notes[id]
			box := obj.(*fyne.Container)
			// NewBorder(nil,nil,check,del,centerBox) 的 Objects = [centerBox, check, del]
			centerBox := box.Objects[0].(*fyne.Container)
			check := box.Objects[1].(*widget.Check)
			del := box.Objects[2].(*widget.Button)

			// centerBox 是 Padded 容器，内部是 VBox(center)
			center := centerBox.Objects[0].(*fyne.Container)
			// center 是 VBox，内部顺序 [label, timeLabel]
			label := center.Objects[0].(*canvas.Text)
			timeLabel := center.Objects[1].(*canvas.Text)

			check.SetChecked(n.Done)
			check.OnChanged = func(checked bool) {
				if err := ap.store.Toggle(n.ID); err != nil {
					dialog.ShowError(err, ap.win)
					return
				}
				ap.refresh()
			}
			label.Text = n.Content
			if n.Done {
				label.Color = color.RGBA{0, 0, 255, 255} // 已完成：蓝色
			} else {
				label.Color = color.RGBA{255, 0, 0, 255} // 未完成：红色
			}
			label.Refresh()
			timeLabel.Text = n.CreatedAt.Format("2006-01-02 15:04") + " " + weekdayCN(n.CreatedAt)
			timeLabel.Refresh()
			del.OnTapped = func() {
				confirm := dialog.NewConfirm("删除便签", "确定要删除这条便签吗？", func(ok bool) {
					if ok {
						if err := ap.store.Remove(n.ID); err != nil {
							dialog.ShowError(err, ap.win)
							return
						}
						ap.refresh()
					}
				}, ap.win)
				confirm.Show()
			}
		},
	)

	ap.emptyHint = widget.NewLabel("暂无便签，在上方输入框添加第一条吧")
	ap.emptyHint.Alignment = fyne.TextAlignCenter
	// 用 Stack 叠加，但通过 refresh 控制空提示的显示/隐藏
	content := container.NewStack(ap.emptyHint, ap.list)

	root := container.NewBorder(inputBar, topBar, nil, nil, content)
	ap.win.SetContent(root)
	ap.win.Resize(fyne.NewSize(400, 620))

	ap.refresh()
}

func (ap *App) refresh() {
	ap.notes = ap.store.List()
	if ap.list != nil {
		ap.list.Refresh()
	}
	// 列表为空时显示提示，否则隐藏
	if ap.emptyHint != nil {
		if len(ap.notes) == 0 {
			ap.emptyHint.Show()
		} else {
			ap.emptyHint.Hide()
		}
	}
}

// weekdayToLabel 将 1-7 转为中文标签
func weekdayToLabel(w int) string {
	labels := []string{"", "周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	if w < 1 || w > 7 {
		return "周五"
	}
	return labels[w]
}

// weekdayCN 根据 time.Time 返回中文星期几
func weekdayCN(t time.Time) string {
	w := int(t.Weekday())
	if w == 0 { // 周日
		w = 7
	}
	return weekdayToLabel(w)
}

// labelToWeekday 将中文标签转为 1-7
func labelToWeekday(label string) int {
	labels := []string{"", "周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	for i := 1; i <= 7; i++ {
		if labels[i] == label {
			return i
		}
	}
	return 5
}

// saveConfig 读取界面上的设置并保存
func (ap *App) saveConfig() {
	wd := labelToWeekday(ap.weekdaySel.Selected)
	var hour, minute int
	if _, err := fmt.Sscanf(ap.hourEntry.Text, "%d", &hour); err != nil || hour < 0 || hour > 23 {
		dialog.ShowError(fmt.Errorf("小时必须是 0-23 的整数"), ap.win)
		return
	}
	if _, err := fmt.Sscanf(ap.minuteEntry.Text, "%d", &minute); err != nil || minute < 0 || minute > 59 {
		dialog.ShowError(fmt.Errorf("分钟必须是 0-59 的整数"), ap.win)
		return
	}

	// 校验每日提醒时间
	var remindHour, remindMinute int
	if _, err := fmt.Sscanf(ap.remindHourEntry.Text, "%d", &remindHour); err != nil || remindHour < 0 || remindHour > 23 {
		dialog.ShowError(fmt.Errorf("提醒小时必须是 0-23 的整数"), ap.win)
		return
	}
	if _, err := fmt.Sscanf(ap.remindMinuteEntry.Text, "%d", &remindMinute); err != nil || remindMinute < 0 || remindMinute > 59 {
		dialog.ShowError(fmt.Errorf("提醒分钟必须是 0-59 的整数"), ap.win)
		return
	}

	ap.config.ReportWeekday = wd
	ap.config.ReportHour = hour
	ap.config.ReportMinute = minute
	ap.config.RemindEnabled = ap.remindCheck.Checked
	ap.config.RemindHour = remindHour
	ap.config.RemindMinute = remindMinute

	if err := store.SaveConfig(ap.dataDir, ap.config); err != nil {
		dialog.ShowError(err, ap.win)
		return
	}
	dialog.ShowInformation("设置已保存",
		fmt.Sprintf("周报将在每%s %02d:%02d 自动生成", weekdayToLabel(wd), hour, minute), ap.win)
}

// showAPIKeyDialog 弹出对话框输入并保存 API Key
func (ap *App) showAPIKeyDialog() {
	entry := widget.NewPasswordEntry()
	entry.SetPlaceHolder("请输入 DeepSeek API Key")
	if ap.config.APIKey != "" {
		entry.SetText(ap.config.APIKey)
	}

	content := container.NewVBox(
		widget.NewLabel("DeepSeek API Key："),
		entry,
	)

	dialog.ShowCustomConfirm("设置 API Key", "保存", "取消", content, func(save bool) {
		if !save {
			return
		}
		key := entry.Text
		if key == "" {
			dialog.ShowInformation("提示", "API Key 不能为空", ap.win)
			return
		}
		ap.config.APIKey = key
		if err := store.SaveConfig(ap.dataDir, ap.config); err != nil {
			dialog.ShowError(err, ap.win)
			return
		}
		dialog.ShowInformation("已保存", "API Key 已保存", ap.win)
	}, ap.win)
}

func (ap *App) generateReport() {
	var done, undone []string
	for _, n := range ap.store.DoneNotes() {
		done = append(done, n.Content)
	}
	for _, n := range ap.store.UndoneNotes() {
		undone = append(undone, n.Content)
	}
	path, err := report.Generate(ap.reportDir, done, undone)
	if err != nil {
		dialog.ShowError(err, ap.win)
		return
	}
	// 生成周报后，清除已完成事项，仅保留未完成事项
	if err := ap.store.ClearDone(); err != nil {
		dialog.ShowError(err, ap.win)
		return
	}
	ap.refresh()
	dialog.ShowInformation("周报已生成",
		fmt.Sprintf("周报已保存到：\n%s\n\n已完成事项已清除，未完成事项已保留。", path), ap.win)
}

// polishLatestReport 对最新的周报文件调用 AI 润色并覆盖保存
func (ap *App) polishLatestReport() {
	if ap.config.APIKey == "" {
		dialog.ShowInformation("提示", "请先在下方「API Key」输入框中填写 DeepSeek API Key，并点击「保存设置」", ap.win)
		return
	}

	latest, err := latestReportFile(ap.reportDir)
	if err != nil {
		dialog.ShowError(err, ap.win)
		return
	}

	content, err := os.ReadFile(latest)
	if err != nil {
		dialog.ShowError(fmt.Errorf("读取周报失败: %w", err), ap.win)
		return
	}

	// 弹窗提示正在润色
	progress := dialog.NewCustom("AI 润色中", "取消", widget.NewLabel("正在调用 DeepSeek 润色周报，请稍候..."), ap.win)
	progress.Show()

	polished, err := ai.PolishReport(ap.config.APIKey, string(content))
	progress.Hide()
	if err != nil {
		dialog.ShowError(err, ap.win)
		return
	}

	// 覆盖原文件
	if err := os.WriteFile(latest, []byte(polished), 0o644); err != nil {
		dialog.ShowError(fmt.Errorf("写入润色结果失败: %w", err), ap.win)
		return
	}

	dialog.ShowInformation("润色完成", fmt.Sprintf("周报已润色并覆盖保存：\n%s", latest), ap.win)
}

// latestReportFile 返回 reports 目录下最新的周报文件路径
func latestReportFile(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("读取周报目录失败: %w", err)
	}
	var latest string
	var latestName string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "周报_") || !strings.HasSuffix(name, ".md") {
			continue
		}
		if name > latestName {
			latestName = name
			latest = filepath.Join(dir, name)
		}
	}
	if latest == "" {
		return "", fmt.Errorf("未找到周报文件，请先生成周报")
	}
	return latest, nil
}

// watchWeeklyReport 定时检查，按配置的星期几和时间自动生成周报
func (ap *App) watchWeeklyReport() {
	for {
		now := time.Now()
		next := ap.nextReportTime(now)
		d := time.Until(next)
		time.Sleep(d)
		ap.generateReport()
	}
}

// nextReportTime 根据配置计算下一次生成周报的时间
func (ap *App) nextReportTime(now time.Time) time.Time {
	// 目标：本周/下周的某一天，配置的小时和分钟
	wd := ap.config.ReportWeekday // 1-7
	hour := ap.config.ReportHour
	minute := ap.config.ReportMinute

	nowWeekday := int(now.Weekday())
	if nowWeekday == 0 {
		nowWeekday = 7 // 周日视为 7
	}

	// 距目标星期几的天数
	daysUntil := wd - nowWeekday
	if daysUntil < 0 || (daysUntil == 0 && (now.Hour() > hour || (now.Hour() == hour && now.Minute() >= minute))) {
		// 已经过了本周的目标时间，则算到下周
		daysUntil += 7
	}

	target := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location()).
		AddDate(0, 0, daysUntil)
	return target
}

// watchDailyRemind 定时检查，每天到点弹窗提醒完善工作日志
func (ap *App) watchDailyRemind() {
	for {
		now := time.Now()
		next := ap.nextRemindTime(now)
		d := time.Until(next)
		time.Sleep(d)
		// 若提醒被关闭则跳过
		if !ap.config.RemindEnabled {
			continue
		}
		ap.showRemind()
	}
}

// nextRemindTime 计算下一次每日提醒的时间（今天或明天的配置时间）
func (ap *App) nextRemindTime(now time.Time) time.Time {
	hour := ap.config.RemindHour
	minute := ap.config.RemindMinute

	target := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if now.Hour() > hour || (now.Hour() == hour && now.Minute() >= minute) {
		// 今天已过提醒时间，算到明天
		target = target.AddDate(0, 0, 1)
	}
	return target
}

// showRemind 弹出每日提醒
func (ap *App) showRemind() {
	ap.win.Show()
	ap.win.RequestFocus()
	dialog.ShowInformation("每日提醒", "请完善本日工作日志", ap.win)
}

func (ap *App) setupTray() {
	if desk, ok := ap.fyneApp.(desktop.App); ok {
		// 设置系统托盘图标
		if icon := loadIcon(); icon != nil {
			desk.SetSystemTrayIcon(icon)
		}
		menu := fyne.NewMenu("周报便签",
			fyne.NewMenuItem("显示主界面", func() {
				ap.win.Show()
				ap.win.RequestFocus()
			}),
			fyne.NewMenuItem("立即生成周报", func() {
				ap.generateReport()
			}),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Quit", nil), // 必须用 "Quit"，Fyne 识别后不会重复追加退出项
		)
		desk.SetSystemTrayMenu(menu)
	}
}
