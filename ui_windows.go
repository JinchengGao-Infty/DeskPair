package main

import (
	"context"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Keep all window state on the message loop's OS thread. Only the event queue
// and the decision channels cross the boundary to the session goroutine.
type deskWindow struct {
	hwnd, instance, background, paper          uintptr
	heading, normal, emphasis, mono            uintptr
	status, peer, invitation, command, history uintptr
	copyBtn, allow, reject, stop               uintptr
	dpi                                        int
	events                                     chan event
	cancel                                     context.CancelFunc
	answer                                     chan bool
	link                                       string
	lines                                      []string
	stopping, ended, closing                   bool
	closeBy                                    time.Time
}

const (
	idCopy = 101 + iota
	idAllow
	idReject
	idStop
	idInvite
	idCommand
	idHistory
	idLicense
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	gdi32         = windows.NewLazySystemDLL("gdi32.dll")
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	createWindow  = user32.NewProc("CreateWindowExW")
	sendMessage   = user32.NewProc("SendMessageW")
	enableWindow  = user32.NewProc("EnableWindow")
	setWindowText = user32.NewProc("SetWindowTextW")
	setTextColor  = gdi32.NewProc("SetTextColor")
)

type winRect struct{ left, top, right, bottom int32 }
type winClass struct {
	style                              uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type winMessage struct {
	hwnd           uintptr
	msg            uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

func wide(s string) *uint16 {
	return windows.StringToUTF16Ptr(strings.ReplaceAll(s, "\x00", "\uFFFD"))
}

func labelText(hwnd uintptr, s string) {
	setWindowText.Call(hwnd, uintptr(unsafe.Pointer(wide(s))))
}

func (d *deskWindow) px(n int) uintptr { return uintptr(n * d.dpi / 96) }

func (d *deskWindow) font(face string, size int, weight uintptr) uintptr {
	f, _, _ := gdi32.NewProc("CreateFontW").Call(-d.px(size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(face))))
	return f
}

func (d *deskWindow) layout() {
	d.heading = d.font("Segoe UI", 25, 700)
	d.normal = d.font("Microsoft YaHei UI", 14, 400)
	d.emphasis = d.font("Microsoft YaHei UI", 15, 600)
	d.mono = d.font("Consolas", 16, 400)
	const (
		childVisible = 0x50000000
		tab          = 0x10000
		ownerDraw    = 0xb
		readonly     = tab | 0x800
		multiline    = readonly | 0x200000 | 0x004 | 0x040
	)
	control := func(kind, title string, flags, id, font uintptr, x, y, w, h int) uintptr {
		hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide(kind))), uintptr(unsafe.Pointer(wide(title))),
			childVisible|flags, d.px(x), d.px(y), d.px(w), d.px(h), d.hwnd, id, d.instance, 0)
		if hwnd == 0 {
			panic(err)
		}
		sendMessage.Call(hwnd, 0x0030, font, 1) // WM_SETFONT
		if kind == "EDIT" {
			pad := d.px(9)
			sendMessage.Call(hwnd, 0xd3, 3, pad|(pad<<16)) // EM_SETMARGINS
		}
		return hwnd
	}
	label := func(title string, font uintptr, x, y, w, h int) uintptr {
		return control("STATIC", title, 0x80, 0, font, x, y, w, h) // SS_NOPREFIX
	}
	button := func(title string, id uintptr, x, y, w int) uintptr {
		return control("BUTTON", title, tab|ownerDraw, id, d.emphasis, x, y, w, 36)
	}
	label("DeskPair", d.heading, 24, 15, 130, 39)
	d.status = label("正在连接公共中继…", d.emphasis, 164, 24, 368, 27)
	d.stop = button("结束协助", idStop, 544, 16, 132)
	label("1     复制邀请，私下发给你信任的协助者", d.emphasis, 24, 71, 644, 25)
	d.invitation = control("EDIT", "", readonly|0x80, idInvite, d.font("Consolas", 14, 400), 24, 106, 508, 26)
	d.copyBtn = button("复制邀请", idCopy, 544, 100, 132)
	label("2     核对协助者的 SSH 指纹和本次 PowerShell 命令", d.emphasis, 24, 157, 652, 26)
	d.peer = label("等待命令请求", d.mono, 24, 186, 652, 24)
	d.command = control("EDIT", "", multiline, idCommand, d.mono, 24, 214, 652, 136)
	warning := "请读完全部命令。批准后会以你的账户执行，可以读写文件、运行程序。"
	if windows.GetCurrentProcessToken().IsElevated() {
		warning = "当前是管理员权限，命令能修改整个系统。建议关闭后以普通用户重新打开。"
	}
	label(warning, d.normal, 24, 359, 652, 24)
	label("60 秒内未确认会自动拒绝", d.normal, 24, 402, 360, 24)
	d.reject = button("拒绝", idReject, 410, 392, 120)
	d.allow = button("允许一次", idAllow, 544, 392, 132)
	label("本次记录", d.emphasis, 24, 443, 652, 25)
	d.history = control("EDIT", "", multiline, idHistory, d.normal, 24, 472, 652, 82)
	label("Upterm 公共中继可见通信内容，请勿传递密码或密钥。", d.normal, 24, 571, 505, 27)
	button("软件许可", idLicense, 544, 562, 132)
	enableWindow.Call(d.copyBtn, 0)
	d.resetReview()
}

func (d *deskWindow) resetReview() {
	d.answer = nil
	enableWindow.Call(d.allow, 0)
	enableWindow.Call(d.reject, 0)
	labelText(d.command, "")
	labelText(d.peer, "暂无待确认的命令")
}

func (d *deskWindow) record(text string) {
	d.lines = append(d.lines, time.Now().Format("15:04:05")+"    "+text)
	if len(d.lines) > 50 {
		d.lines = d.lines[1:]
	}
	labelText(d.history, strings.Join(d.lines, "\r\n"))
	sendMessage.Call(d.history, 0x00b1, 0x7fffffff, 0x7fffffff) // EM_SETSEL, clamp to end
	sendMessage.Call(d.history, 0x00b7, 0, 0)                   // EM_SCROLLCARET
}

func (d *deskWindow) stopSession() {
	if d.stopping {
		return
	}
	d.stopping = true
	d.cancel()
	d.resetReview()
	d.link = ""
	labelText(d.invitation, "")
	labelText(d.status, "正在结束协助…")
	enableWindow.Call(d.stop, 0)
	enableWindow.Call(d.copyBtn, 0)
}

func (d *deskWindow) consume(e event) {
	switch e.kind {
	case "end":
		d.stopSession()
		d.ended = true
		labelText(d.status, "协助已结束")
		d.record(e.text)
		labelText(d.stop, "关闭")
		enableWindow.Call(d.stop, 1)
	case "log":
		d.record(e.text)
	case "ready":
		if d.stopping {
			return
		}
		d.link = e.text
		labelText(d.invitation, d.link)
		enableWindow.Call(d.copyBtn, 1)
		labelText(d.status, "已就绪   ·   等待请求")
		d.record("会话最长 30 分钟，每次运行命令前都需要你确认。")
	case "request":
		if d.stopping || d.answer != nil {
			e.answer <- false
			return
		}
		d.answer = e.answer
		labelText(d.status, "有新请求   ·   请确认")
		labelText(d.peer, e.peer)
		labelText(d.command, e.text)
		enableWindow.Call(d.reject, 1)
		enableWindow.Call(d.allow, 1)
		user32.NewProc("FlashWindow").Call(d.hwnd, 1)
	case "clear":
		if d.answer != nil && d.answer == e.answer {
			d.resetReview()
			labelText(d.status, "已就绪   ·   等待请求")
		}
	}
}

func (d *deskWindow) click(id uintptr) {
	switch id {
	case idLicense:
		if err := showLicenses(); err != nil {
			d.record("无法打开软件许可 " + err.Error())
		}
	case idStop:
		if d.ended {
			user32.NewProc("DestroyWindow").Call(d.hwnd)
			return
		}
		d.stopSession()
	case idCopy:
		if d.link == "" {
			return
		}
		if copyInvitation(d.hwnd, d.link) {
			d.record("邀请已复制到剪贴板。")
		} else {
			d.record("无法写入剪贴板，请选中邀请文字后手动复制。")
			user32.NewProc("SetFocus").Call(d.invitation)
			sendMessage.Call(d.invitation, 0xb1, 0, ^uintptr(0))
		}
	case idReject, idAllow:
		if d.answer == nil || d.stopping {
			return
		}
		d.answer <- id == idAllow
		d.resetReview()
		labelText(d.status, "已就绪   ·   等待请求")
	}
}

func copyInvitation(hwnd uintptr, s string) bool {
	if ok, _, _ := user32.NewProc("OpenClipboard").Call(hwnd); ok == 0 {
		return false
	}
	defer user32.NewProc("CloseClipboard").Call()
	data, err := windows.UTF16FromString(s)
	if err != nil {
		return false
	}
	mem, _, _ := kernel32.NewProc("GlobalAlloc").Call(2, uintptr(len(data)*2))
	if mem == 0 {
		return false
	}
	ptr, _, _ := kernel32.NewProc("GlobalLock").Call(mem)
	if ptr != 0 {
		copy(unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(data)), data)
		kernel32.NewProc("GlobalUnlock").Call(mem)
		if ok, _, _ := user32.NewProc("EmptyClipboard").Call(); ok != 0 {
			// CF_UNICODETEXT. On success the clipboard takes ownership.
			if ok, _, _ := user32.NewProc("SetClipboardData").Call(13, mem); ok != 0 {
				return true
			}
		}
	}
	kernel32.NewProc("GlobalFree").Call(mem)
	return false
}

// DRAWITEMSTRUCT, for the push buttons. Windows colors are 0xBBGGRR.
type buttonDraw struct {
	kind, id, item, action, state uint32
	hwnd, dc                      uintptr
	box                           winRect
	data                          uintptr
}

func (d *deskWindow) drawButton(b *buttonDraw) {
	fill, ink := uintptr(0xdcdbe8), uintptr(0x382517)
	switch b.id {
	case idCopy, idAllow:
		fill, ink = 0xae6040, 0xffffff
	case idStop:
		fill, ink = 0xe5e5fd, 0x3024a5
	}
	if b.state&1 != 0 {
		fill, ink = 0x633520, 0xffffff
	}
	if b.state&4 != 0 {
		fill, ink = 0xefeae5, 0x998574
	}
	brush, _, _ := gdi32.NewProc("CreateSolidBrush").Call(fill)
	rect := uintptr(unsafe.Pointer(&b.box))
	user32.NewProc("FillRect").Call(b.dc, rect, brush)
	gdi32.NewProc("DeleteObject").Call(brush)
	old, _, _ := gdi32.NewProc("SelectObject").Call(b.dc, d.emphasis)
	gdi32.NewProc("SetBkMode").Call(b.dc, 1)
	setTextColor.Call(b.dc, ink)
	var title [32]uint16
	p := unsafe.Pointer(&title[0])
	user32.NewProc("GetWindowTextW").Call(b.hwnd, uintptr(p), uintptr(len(title)))
	user32.NewProc("DrawTextW").Call(b.dc, uintptr(p), ^uintptr(0), rect, 0x25)
	gdi32.NewProc("SelectObject").Call(b.dc, old)
	if b.state&0x10 != 0 {
		user32.NewProc("DrawFocusRect").Call(b.dc, rect)
	}
}

func (d *deskWindow) proc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case 0x0111: // WM_COMMAND
		if w>>16 == 0 {
			d.click(w & 0xffff)
		}
	case 0x0113: // WM_TIMER
		for n := len(d.events); n > 0 && !d.ended; n-- {
			d.consume(<-d.events)
		}
		if d.closing && (d.ended || !time.Now().Before(d.closeBy)) {
			user32.NewProc("DestroyWindow").Call(hwnd)
		}
	case 0x0138: // WM_CTLCOLORSTATIC also handles read-only edit controls.
		setTextColor.Call(w, 0x422c19)
		if l == d.invitation || l == d.command || l == d.history {
			gdi32.NewProc("SetBkColor").Call(w, 0xffffff)
			return d.paper
		}
		if l == d.status {
			setTextColor.Call(w, 0x98561a)
		}
		gdi32.NewProc("SetBkColor").Call(w, 0xfbf8f5)
		return d.background
	case 0x002b: // WM_DRAWITEM
		d.drawButton((*buttonDraw)(unsafe.Pointer(l)))
		return 1
	case 0x0010: // WM_CLOSE
		if d.ended {
			user32.NewProc("DestroyWindow").Call(hwnd)
			return 0
		}
		if !d.closing {
			d.closing = true
			d.closeBy = time.Now().Add(3 * time.Second)
			d.stopSession()
		}
	case 0x0002: // WM_DESTROY
		user32.NewProc("PostQuitMessage").Call(0)
	default:
		r, _, _ := user32.NewProc("DefWindowProcW").Call(hwnd, uintptr(msg), w, l)
		return r
	}
	return 0
}

func runUI() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := &deskWindow{cancel: cancel, events: make(chan event, 32)}

	dpi, _, _ := user32.NewProc("GetDpiForSystem").Call()
	d.dpi = int(dpi)
	var area winRect
	user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0)
	width, height := int(area.right-area.left), int(area.bottom-area.top)
	d.dpi = min(d.dpi, (width-20)*96/700, (height-56)*96/605)
	d.instance, _, _ = kernel32.NewProc("GetModuleHandleW").Call(0)
	d.background, _, _ = gdi32.NewProc("CreateSolidBrush").Call(0xfbf8f5)
	d.paper, _, _ = gdi32.NewProc("CreateSolidBrush").Call(0xffffff)
	cursor, _, _ := user32.NewProc("LoadCursorW").Call(0, 32512)
	icon, _, _ := user32.NewProc("LoadIconW").Call(d.instance, uintptr(unsafe.Pointer(wide("APP"))))
	class := winClass{icon: icon, proc: windows.NewCallback(d.proc), instance: d.instance, cursor: cursor, background: d.background, name: wide("DeskPairWindow")}
	if result, _, err := user32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class))); result == 0 {
		panic(err)
	}
	const style = 0x00ca0000 // WS_CAPTION, WS_SYSMENU, WS_MINIMIZEBOX
	box := winRect{right: int32(d.px(700)), bottom: int32(d.px(605))}
	user32.NewProc("AdjustWindowRect").Call(uintptr(unsafe.Pointer(&box)), style, 0)
	cx, cy := int(box.right-box.left), int(box.bottom-box.top)
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(wide("DeskPair 远程协助"))),
		style, uintptr(int(area.left)+(width-cx)/2), uintptr(int(area.top)+(height-cy)/2), uintptr(cx), uintptr(cy), 0, 0, d.instance, 0)
	if hwnd == 0 {
		panic(err)
	}
	d.hwnd = hwnd
	d.layout()
	user32.NewProc("ShowWindow").Call(hwnd, 5)
	if timer, _, err := user32.NewProc("SetTimer").Call(hwnd, 1, 80, 0); timer == 0 {
		panic(err)
	}
	go serve(ctx, d.events)

	var m winMessage
	for {
		p := unsafe.Pointer(&m)
		ok, _, _ := user32.NewProc("GetMessageW").Call(uintptr(p), 0, 0, 0)
		if int32(ok) <= 0 {
			return
		}
		// Enter must never confirm a request, even if a button retains focus.
		if m.msg == 0x100 && m.wParam == 13 {
			continue
		}
		if handled, _, _ := user32.NewProc("IsDialogMessageW").Call(hwnd, uintptr(p)); handled != 0 {
			continue
		}
		user32.NewProc("TranslateMessage").Call(uintptr(p))
		user32.NewProc("DispatchMessageW").Call(uintptr(p))
	}
}
