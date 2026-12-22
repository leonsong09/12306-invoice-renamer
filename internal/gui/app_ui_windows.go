//go:build windows

package gui

import (
	"TrainTicketsTool/internal/processor"
	"errors"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	uiMargin    int32 = 12
	uiLabelW    int32 = 76
	uiGapSmall  int32 = 8
	uiEditW     int32 = 570
	uiBrowseW   int32 = 104
	uiRowH      int32 = 26
	uiRowGap    int32 = 10
	uiWindowH   int32 = 310
	uiLogH      int32 = 78
	uiTopStartY int32 = 12
	uiRadioW    int32 = 250
	uiRadioGap  int32 = 20
	uiStartBtnW int32 = 140
	uiStartBtnH int32 = 30
	uiLogLabelY int32 = 4
	uiAboutW    int32 = 116
	uiAboutH    int32 = 28

	// autoOutputDirName 是选择输入目录后自动建议的输出文件夹名（位于输入目录内）。
	autoOutputDirName = "已整理_报销票据"
)

var uiWindowW int32 = uiMargin + uiLabelW + uiGapSmall + uiEditW + uiGapSmall + uiBrowseW + uiMargin

func (a *app) onCreate(hwnd syscall.Handle) error {
	if err := a.initIcons(hwnd); err != nil {
		return err
	}
	setClientWindowSize(hwnd, uiWindowW, uiWindowH)
	setWindowText(hwnd, windowTitle())

	y := uiTopStartY
	y = a.createInputRow(hwnd, y)
	y = a.createOutputRow(hwnd, y)
	y = a.createDateRow(hwnd, y)
	y = a.createStartRow(hwnd, y)
	y = a.createLogArea(hwnd, y)
	a.createBottomBar(hwnd, y)

	a.applyInitialPaths()
	if err := a.handleFirstRun(hwnd); err != nil {
		return err
	}
	return nil
}

func (a *app) createInputRow(hwnd syscall.Handle, y int32) int32 {
	createStatic(hwnd, "输入目录：", uiMargin, y+uiLogLabelY, uiLabelW, uiRowH)
	a.inputEdit = createEdit(hwnd, idInputEdit, uiMargin+uiLabelW+uiGapSmall, y, uiEditW, uiRowH)
	a.inputBrowse = createButton(hwnd, idInputBrowse, "选择…", uiMargin+uiLabelW+uiGapSmall+uiEditW+uiGapSmall, y, uiBrowseW, uiRowH)
	return y + uiRowH + uiRowGap
}

func (a *app) createOutputRow(hwnd syscall.Handle, y int32) int32 {
	createStatic(hwnd, "输出目录：", uiMargin, y+uiLogLabelY, uiLabelW, uiRowH)
	a.outputEdit = createEdit(hwnd, idOutputEdit, uiMargin+uiLabelW+uiGapSmall, y, uiEditW, uiRowH)
	a.outputBrowse = createButton(hwnd, idOutputBrowse, "选择…", uiMargin+uiLabelW+uiGapSmall+uiEditW+uiGapSmall, y, uiBrowseW, uiRowH)
	return y + uiRowH + uiRowGap
}

func (a *app) createDateRow(hwnd syscall.Handle, y int32) int32 {
	createStatic(hwnd, "日期：", uiMargin, y+uiLogLabelY, uiLabelW, uiRowH)
	radioX := uiMargin + uiLabelW + uiGapSmall
	// 组内第一个单选框带 WS_GROUP，键盘方向键在两个日期选项间形成一组。
	a.dateTravel = createRadioWithStyle(hwnd, idDateTravel, "乘车/出行日期（推荐）", radioX, y, uiRadioW, uiRowH, true, wsGroup)
	a.dateIssue = createRadio(hwnd, idDateIssue, "开票日期", radioX+uiRadioW+uiRadioGap, y, uiRadioW, uiRowH, false)
	return y + uiRowH + uiRowGap
}

func (a *app) createStartRow(hwnd syscall.Handle, y int32) int32 {
	a.startButton = createDefButton(hwnd, idStartButton, "开始整理", uiMargin, y, uiStartBtnW, uiStartBtnH)
	// 收口日期单选框的 WS_GROUP 方向键组（组界到下一个 WS_GROUP 控件为止）。
	addWindowStyle(a.startButton, wsGroup)
	a.groupByKind = createCheckbox(hwnd, idGroupByKind, "按类型分文件夹（火车票 / 数电票 / 滴滴行程单）", uiMargin+uiStartBtnW+16, y+2, 420, uiRowH, a.startGroupByKind)
	return y + uiStartBtnH + uiRowGap
}

func (a *app) createLogArea(hwnd syscall.Handle, y int32) int32 {
	createStatic(hwnd, "处理日志（OK 成功 / SKIP 重复跳过 / ERR 失败）：", uiMargin, y, 480, 18)
	logY := y + 22
	a.logEdit = createLogEdit(hwnd, idLogEdit, uiMargin, logY, uiWindowW-(uiMargin*2), uiLogH)
	return logY + uiLogH + uiRowGap
}

// createBottomBar 底部栏：左侧隐私提示，右下角「关于与支持」入口。
func (a *app) createBottomBar(hwnd syscall.Handle, y int32) {
	createStatic(hwnd, "纯本地离线 · 不联网、不收集任何数据", uiMargin, y+uiLogLabelY, 480, 20)
	a.aboutButton = createButton(hwnd, idAboutButton, "关于与支持", uiWindowW-uiMargin-uiAboutW, y, uiAboutW, uiAboutH)
}

func (a *app) applyInitialPaths() {
	if strings.TrimSpace(a.startInputDir) != "" {
		a.suppressOutputChange = true
		setWindowText(a.inputEdit, a.startInputDir)
		a.suppressOutputChange = false
	}
	if strings.TrimSpace(a.startOutputDir) != "" {
		a.suppressOutputChange = true
		setWindowText(a.outputEdit, a.startOutputDir)
		a.suppressOutputChange = false
	}
	if a.startGroupByKind {
		sendMessage(a.groupByKind, bmSetCheck, bstChecked, 0)
	}
	if a.startDateField == "issue" {
		sendMessage(a.dateTravel, bmSetCheck, 0, 0)
		sendMessage(a.dateIssue, bmSetCheck, bstChecked, 0)
	}
}

func (a *app) onCommand(hwnd syscall.Handle, wParam uintptr) {
	switch loword(wParam) {
	case idInputBrowse:
		if dir, ok := browseForFolder(hwnd, "选择票据所在文件夹"); ok {
			setWindowText(a.inputEdit, dir)
			a.autoFillOutputDir(dir)
			a.trySaveSettingsFromEdits(hwnd)
		}
	case idOutputBrowse:
		if dir, ok := browseForFolder(hwnd, "选择整理后的输出文件夹"); ok {
			setWindowText(a.outputEdit, dir)
			a.outputUserPicked = true
			a.trySaveSettingsFromEdits(hwnd)
		}
	case idStartButton:
		a.startProcessing(hwnd)
	case idAboutButton:
		openAboutWindow(hwnd)
	default:
		return
	}
}

// autoFillOutputDir 在选择输入目录后给出「<输入目录>\已整理_报销票据」默认输出。
// 只覆盖空值、旧版默认 output 目录或本程序之前自动填入的路径，避免冲掉用户手选目录。
func (a *app) autoFillOutputDir(inputDir string) {
	current, _ := getWindowText(a.outputEdit)
	suggested, ok := suggestOutputDir(inputDir, current, a.lastAutoOutput, a.defaultOutputPath, a.outputUserPicked)
	if !ok {
		return
	}
	a.suppressOutputChange = true
	setWindowText(a.outputEdit, suggested)
	a.suppressOutputChange = false
	a.lastAutoOutput = suggested
	a.outputUserPicked = false
}

// suggestOutputDir 决定选完输入目录后是否用「<输入目录>\已整理_报销票据」覆盖输出框：
// 用户手选过输出目录时不动；当前值仍是自动值（空/上次自动/旧默认 output）时才覆盖。
func suggestOutputDir(inputDir, currentOutput, lastAutoOutput, defaultOutputPath string, userPicked bool) (string, bool) {
	inputDir = strings.TrimSpace(inputDir)
	if inputDir == "" || userPicked {
		return "", false
	}
	if !isAutoLikeOutput(strings.TrimSpace(currentOutput), lastAutoOutput, defaultOutputPath) {
		return "", false
	}
	return filepath.Join(inputDir, autoOutputDirName), true
}

// isAutoLikeOutput 判断当前输出目录是否仍是「自动值」：
// 空值、上一次自动填入的路径、旧默认的 exe 同目录 output，或自动目录名「已整理_报销票据」。
func isAutoLikeOutput(current, lastAutoOutput, defaultOutputPath string) bool {
	cur := normalizeDirPath(current)
	if cur == "" {
		return true
	}
	if last := normalizeDirPath(lastAutoOutput); last != "" && strings.EqualFold(cur, last) {
		return true
	}
	if def := normalizeDirPath(defaultOutputPath); def != "" && strings.EqualFold(cur, def) {
		return true
	}
	base := filepath.Base(cur)
	return strings.EqualFold(base, autoOutputDirName)
}

func normalizeDirPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

func (a *app) startProcessing(hwnd syscall.Handle) {
	if a.worker != nil {
		return
	}

	cfg, err := a.buildConfigFromEdits()
	if err != nil {
		return
	}
	if err := a.ensureDirsForRun(hwnd, cfg); err != nil {
		showErrorBox("目录错误", err.Error())
		return
	}
	a.lastOutputDir = cfg.OutputDir
	a.saveSettingsFromConfig(cfg)

	clearLog(a.logEdit)
	disableControls(a, true)

	w := &worker{
		logCh:  make(chan string, logBufferSize),
		doneCh: make(chan workerDone, 1),
	}
	a.worker = w

	setTimer(hwnd, timerID, uiPollIntervalMs)
	go runWorker(cfg, w)
}

func (a *app) onTimer(hwnd syscall.Handle) {
	if a.worker == nil {
		return
	}
	drainLog(a.logEdit, a.worker.logCh)

	select {
	case done := <-a.worker.doneCh:
		killTimer(hwnd, timerID)
		drainLog(a.logEdit, a.worker.logCh)
		a.worker = nil
		disableControls(a, false)
		a.showDone(hwnd, done)
	default:
		return
	}
}

func (a *app) showDone(hwnd syscall.Handle, done workerDone) {
	if done.err != nil {
		showErrorBox("处理失败", done.err.Error())
		return
	}
	showDoneDialog(hwnd, done.sum, a.lastOutputDir)
}

func validateRequiredText(value string, field string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New(field + "为空")
	}
	return nil
}

func (a *app) handleFirstRun(hwnd syscall.Handle) error {
	if !a.firstRun {
		return nil
	}
	a.firstRun = false

	if err := promptCreateMissingDefaultDirs(hwnd, a.startInputDir, a.startOutputDir); err != nil {
		return err
	}
	if err := saveSettingsAtomic(a.settingsPath, settingsV1{InputDir: a.startInputDir, OutputDir: a.startOutputDir, GroupByKind: a.startGroupByKind, DateField: a.startDateField}); err != nil {
		showErrorBox("保存设置失败", err.Error())
	}
	return nil
}

func (a *app) buildConfigFromEdits() (processor.Config, error) {
	inputDir, err := getWindowText(a.inputEdit)
	if err != nil {
		showErrorBox("读取输入目录失败", err.Error())
		return processor.Config{}, err
	}
	outputDir, err := getWindowText(a.outputEdit)
	if err != nil {
		showErrorBox("读取输出目录失败", err.Error())
		return processor.Config{}, err
	}
	cfg, err := buildConfig(inputDir, outputDir, isChecked(a.dateTravel), isChecked(a.groupByKind))
	if err != nil {
		showErrorBox("参数错误", err.Error())
		return processor.Config{}, err
	}
	return cfg, nil
}

func (a *app) ensureDirsForRun(hwnd syscall.Handle, cfg processor.Config) error {
	if err := ensureDirExistsOrPromptCreate(hwnd, "输入目录", cfg.InputDir); err != nil {
		return err
	}
	return ensureDirExistsOrPromptCreate(hwnd, "输出目录", cfg.OutputDir)
}

func (a *app) saveSettingsFromConfig(cfg processor.Config) {
	if err := saveSettingsAtomic(a.settingsPath, settingsV1{InputDir: cfg.InputDir, OutputDir: cfg.OutputDir, GroupByKind: cfg.GroupByKind, DateField: cfg.DateField.String()}); err != nil {
		showErrorBox("保存设置失败", err.Error())
	}
}

func (a *app) trySaveSettingsFromEdits(hwnd syscall.Handle) {
	inputDir, err := getWindowText(a.inputEdit)
	if err != nil {
		showErrorBox("读取输入目录失败", err.Error())
		return
	}
	outputDir, err := getWindowText(a.outputEdit)
	if err != nil {
		showErrorBox("读取输出目录失败", err.Error())
		return
	}
	if strings.TrimSpace(inputDir) == "" || strings.TrimSpace(outputDir) == "" {
		return
	}

	cfg, err := buildConfig(inputDir, outputDir, isChecked(a.dateTravel), isChecked(a.groupByKind))
	if err != nil {
		showErrorBox("参数错误", err.Error())
		return
	}
	a.saveSettingsFromConfig(cfg)
}
