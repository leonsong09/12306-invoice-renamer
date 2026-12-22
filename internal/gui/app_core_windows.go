//go:build windows

package gui

import (
	"TrainTicketsTool/internal/processor"
	"TrainTicketsTool/internal/version"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	appTitlePrefix = "报销票据整理器"

	repoURL     = "https://github.com/leonsong09/12306-invoice-renamer"
	repoStarURL = repoURL

	// devDisplayVersion 是本地 dev 构建（version.Version=="dev"）时标题展示的版本线。
	devDisplayVersion = "v0.3.0"

	timerID          = 1
	uiPollIntervalMs = 100

	logBufferSize = 256

	wmCreateFailed = ^uintptr(0)
)

// windowTitle 返回主窗口标题：发布版带注入的版本号，本地 dev 构建显示当前版本线。
func windowTitle() string {
	v := version.Version
	if v == "" || v == "dev" {
		v = devDisplayVersion
	}
	return appTitlePrefix + " " + v
}

// versionLabel 返回用于界面展示的版本号（带 v 前缀）。
func versionLabel() string {
	v := version.Version
	if v == "" || v == "dev" {
		return devDisplayVersion
	}
	if len(v) > 0 && v[0] != 'v' {
		return "v" + v
	}
	return v
}

// defIDResult 构造 DM_GETDEFID 返回值：低字=默认按钮 ID，高字=DC_HASDEFID。
func defIDResult(id int) uintptr {
	return uintptr(id) | uintptr(dcHasDefID)<<16
}

const (
	idInputEdit    = 1001
	idInputBrowse  = 1002
	idOutputEdit   = 1003
	idOutputBrowse = 1004
	idDateTravel   = 1005
	idDateIssue    = 1006
	idStartButton  = 1007
	idLogEdit      = 1008
	idGroupByKind  = 1009
	idAboutButton  = 1010

	idReimburserEdit  = 1011
	idPrefixEdit      = 1012
	idPresetCombo     = 1013
	idCustomFieldsBtn = 1014
)

type app struct {
	hwnd syscall.Handle
	dpi  int32

	fonts   uiFonts
	brushes uiBrushes
	rc      mainRects

	focusedField int // 0 无 / 1 输入目录 / 2 输出目录 / 3 报销人 / 4 前缀
	logHint      bool
	status       statusState

	startInputDir    string
	startOutputDir   string
	startGroupByKind bool
	startDateField   string
	settingsPath     string
	firstRun         bool

	startNamingPreset string
	startPrefix       string
	startReimburser   string
	startFieldOrder   []string
	namingFields      []string

	iconBig   syscall.Handle
	iconSmall syscall.Handle

	inputEdit    syscall.Handle
	inputBrowse  syscall.Handle
	outputEdit   syscall.Handle
	outputBrowse syscall.Handle
	dateTravel   syscall.Handle
	dateIssue    syscall.Handle
	groupByKind  syscall.Handle
	startButton  syscall.Handle
	logEdit      syscall.Handle
	aboutButton  syscall.Handle

	reimburserEdit  syscall.Handle
	prefixEdit      syscall.Handle
	presetCombo     syscall.Handle
	customFieldsBtn syscall.Handle

	outputUserPicked     bool
	suppressOutputChange bool
	lastAutoOutput       string
	defaultOutputPath    string
	lastOutputDir        string

	worker *worker
}

type worker struct {
	logCh      chan string
	doneCh     chan workerDone
	progressCh chan processor.Progress
}

type workerDone struct {
	sum processor.Summary
	err error
}

func newApp(paths startPaths) *app {
	return &app{
		startInputDir:     paths.inputDir,
		startOutputDir:    paths.outputDir,
		startGroupByKind:  paths.groupByKind,
		startDateField:    paths.dateField,
		startNamingPreset: paths.namingPreset,
		startPrefix:       paths.prefix,
		startReimburser:   paths.reimburser,
		startFieldOrder:   paths.fieldOrder,
		namingFields:      processor.NormalizeFieldOrder(paths.fieldOrder),
		settingsPath:      paths.settingsPath,
		firstRun:          paths.firstRun,
		defaultOutputPath: filepath.Join(filepath.Dir(paths.settingsPath), defaultOutputDirName),
	}
}

func (a *app) run() error {
	if err := coInitialize(); err != nil {
		return err
	}
	defer coUninitialize()

	className := syscall.StringToUTF16Ptr("InvoiceGuiMainWindow")
	hInstance := getModuleHandle()
	windowProc := syscall.NewCallback(wndProc)

	if err := registerWindowClass(className, hInstance, windowProc); err != nil {
		return err
	}

	hwnd, err := createMainWindow(className, hInstance, unsafe.Pointer(a))
	if err != nil {
		return err
	}
	a.hwnd = hwnd

	showWindow(hwnd)
	updateWindow(hwnd)

	return messageLoop()
}

func wndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNCCreate:
		cs := (*createStruct)(ptrFromUintptr(lParam))
		setWindowUserData(hwnd, uintptr(cs.lpCreateParams))
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCreate:
		a := getApp(hwnd)
		if a == nil {
			return defWindowProc(hwnd, msg, wParam, lParam)
		}
		if err := a.onCreate(hwnd); err != nil {
			a.onDestroy()
			showErrorBox("初始化失败", "创建界面时出错，请重新启动程序；若仍失败，请把下面的信息反馈给作者。\n\n详细信息："+err.Error())
			return wmCreateFailed
		}
		return 0
	case wmCommand:
		a := getApp(hwnd)
		if a == nil {
			return defWindowProc(hwnd, msg, wParam, lParam)
		}
		if loword(wParam) == idCancel {
			// 主窗不响应 Esc 关闭，避免误退出。
			return 0
		}
		switch hiword(wParam) {
		case enSetFocus:
			switch loword(wParam) {
			case idInputEdit:
				a.focusedField = 1
				invalidateRect(hwnd, nil)
			case idOutputEdit:
				a.focusedField = 2
				invalidateRect(hwnd, nil)
			case idReimburserEdit:
				a.focusedField = 3
				invalidateRect(hwnd, nil)
			case idPrefixEdit:
				a.focusedField = 4
				invalidateRect(hwnd, nil)
			}
			return 0
		case enKillFocus:
			switch loword(wParam) {
			case idInputEdit, idOutputEdit, idReimburserEdit, idPrefixEdit:
				a.focusedField = 0
				invalidateRect(hwnd, nil)
			}
			return 0
		case enChange:
			if loword(wParam) == idReimburserEdit || loword(wParam) == idPrefixEdit {
				invalidateRect(hwnd, &a.rc.previewBar)
			}
			// 输出目录被手动键入时，视为用户自选，后续不再自动覆盖。
			if loword(wParam) == idOutputEdit && !a.suppressOutputChange {
				a.outputUserPicked = true
			}
			return 0
		case cbnSelChange:
			if loword(wParam) == idPresetCombo {
				invalidateRect(hwnd, &a.rc.previewBar)
			}
			return 0
		case bnClicked:
			if loword(wParam) == idDateTravel || loword(wParam) == idDateIssue {
				invalidateRect(hwnd, &a.rc.previewBar)
			}
		}
		a.onCommand(hwnd, wParam)
		return 0
	case dmGetDefID:
		return defIDResult(idStartButton)
	case wmTimer:
		a := getApp(hwnd)
		if a == nil {
			return defWindowProc(hwnd, msg, wParam, lParam)
		}
		a.onTimer(hwnd)
		return 0
	case wmPaint, wmPrintClient, wmEraseBkgnd, wmDrawItem, wmSize, wmGetMinMaxInfo, wmDPICHanged,
		wmCtlColorBtn, wmCtlColorEdit, wmCtlColorStatic, wmLButtonDown:
		a := getApp(hwnd)
		if a == nil {
			return defWindowProc(hwnd, msg, wParam, lParam)
		}
		return a.handleMainMessage(hwnd, msg, wParam, lParam)
	case wmClose:
		if a := getApp(hwnd); a != nil {
			a.saveSettingsFromEditsQuiet()
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmDestroy:
		a := getApp(hwnd)
		if a != nil {
			a.onDestroy()
		}
		killTimer(hwnd, timerID)
		postQuitMessage()
		return 0
	default:
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
}

func getApp(hwnd syscall.Handle) *app {
	ptr := getWindowUserData(hwnd)
	if ptr == 0 {
		return nil
	}
	return (*app)(ptrFromUintptr(ptr))
}
