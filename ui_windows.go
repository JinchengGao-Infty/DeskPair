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
	mode, grant, restore                       uintptr
	relay, legacy, apply, path, caution        uintptr
	dpi                                        int
	events                                     chan event
	cancel                                     context.CancelFunc
	next                                       *connectionChoice
	usingUpterm                                bool
	pending                                    *event
	revoke                                     func()
	grantedPeer                                string
	link                                       string
	lines                                      []string
	stopping, ended, closing                   bool
	closeBy                                    time.Time
}

type connectionChoice struct {
	relay  string
	legacy bool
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
	idRelay
	idLegacy
	idApply
	idPath
	idGrant
	idRestore
	idMode
	windowWidth  = 740
	windowHeight = 698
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
	d.status = label("", d.emphasis, 157, 24, 206, 26)
	d.path = control("STATIC", "", 0x80, idPath, d.normal, 366, 25, 210, 25)
	d.stop = button("结束协助", idStop, 584, 16, 132)
	label("DERP 中继", d.emphasis, 24, 74, 93, 26)
	d.relay = control("EDIT", "", tab|0x80, idRelay, d.normal, 118, 71, 454, 26)
	sendMessage.Call(d.relay, 0x1501, 1, uintptr(unsafe.Pointer(wide("留空自动选择，或填域名，如 derp.example.org:8443")))) // EM_SETCUEBANNER
	d.apply = button("应用并重连", idApply, 584, 65, 132)
	d.legacy = control("BUTTON", "使用 Upterm 兼容模式", tab|3, idLegacy, d.normal, 24, 108, 194, 26)
	d.caution = label("仅兼容模式下，中继可查看命令和结果。", d.normal, 227, 111, 489, 24)

	label("1     邀请需保密，只私发给信任的协助者", d.emphasis, 24, 150, 692, 25)
	d.invitation = control("EDIT", "", multiline, idInvite, d.font("Consolas", 14, 400), 24, 179, 548, 65)
	d.copyBtn = button("复制完整邀请", idCopy, 584, 192, 132)
	label("2     核对协助者的指纹和本次 PowerShell 命令", d.emphasis, 24, 260, 388, 26)
	d.mode = control("STATIC", "逐条确认", 0x82, idMode, d.emphasis, 413, 260, 159, 26)
	d.restore = button("恢复逐条确认", idRestore, 584, 250, 132)
	user32.NewProc("ShowWindow").Call(d.restore, 0)
	d.peer = label("等待命令请求", d.mono, 24, 288, 692, 24)
	d.command = control("EDIT", "", multiline, idCommand, d.mono, 24, 315, 692, 129)
	warning := "请读完全部命令。批准后会以你的账户执行，可以读写文件、运行程序。"
	if windows.GetCurrentProcessToken().IsElevated() {
		warning = "当前是管理员权限，命令能修改整个系统。建议关闭后以普通用户重新打开。"
	}
	label(warning, d.normal, 24, 453, 692, 24)
	label("60 秒内未确认会自动拒绝", d.normal, 24, 494, 253, 24)
	d.grant = button("授权本次诊断", idGrant, 284, 484, 152)
	d.reject = button("拒绝", idReject, 450, 484, 120)
	d.allow = button("允许一次", idAllow, 584, 484, 132)
	label("本次记录", d.emphasis, 24, 532, 692, 25)
	d.history = control("EDIT", "", multiline, idHistory, d.normal, 24, 561, 692, 78)
	label("请勿在命令或输出中包含密码和密钥。重新连接后需发送新邀请。", d.normal, 24, 661, 548, 27)
	button("软件许可", idLicense, 584, 651, 132)
	enableWindow.Call(d.copyBtn, 0)
	d.resetReview()
}

func (d *deskWindow) resetReview() {
	d.pending = nil
	enableWindow.Call(d.grant, 0)
	enableWindow.Call(d.allow, 0)
	enableWindow.Call(d.reject, 0)
	labelText(d.command, "")
	if d.grantedPeer != "" {
		labelText(d.peer, d.grantedPeer)
	} else {
		labelText(d.peer, "暂无待确认的命令")
	}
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

func (d *deskWindow) legacySelected() bool {
	checked, _, _ := sendMessage.Call(d.legacy, 0xf0, 0, 0) // BM_GETCHECK
	return checked == 1
}

func (d *deskWindow) settings() connectionChoice {
	if d.legacySelected() {
		return connectionChoice{legacy: true}
	}
	length, _, _ := user32.NewProc("GetWindowTextLengthW").Call(d.relay)
	buf := make([]uint16, length+1)
	user32.NewProc("GetWindowTextW").Call(d.relay, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return connectionChoice{relay: strings.TrimSpace(windows.UTF16ToString(buf))}
}

// Never reuse a queue across sessions. In-flight requests from the previous
// host must not populate the new window, even if the relay name is unchanged.
func (d *deskWindow) startSession(choice connectionChoice) {
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.events = make(chan event, 32)
	d.next = nil
	d.stopping, d.ended = false, false
	d.usingUpterm = choice.legacy
	labelText(d.status, "正在连接…")
	labelText(d.stop, "结束协助")
	enableWindow.Call(d.stop, 1)
	enableWindow.Call(d.apply, 1)
	if choice.legacy {
		labelText(d.path, "Upterm  ·  中继可见内容")
		d.record("已选择 Upterm，中继可查看命令和结果。")
	} else {
		labelText(d.path, "Tailcat  ·  端到端加密")
		if choice.relay == "" {
			d.record("自动选择公共 DERP 中继，连接后尝试直连。")
		} else {
			d.record("使用指定的 DERP 中继，连接后尝试直连。")
		}
	}
	go serve(ctx, d.events, choice.relay, choice.legacy)
}

func (d *deskWindow) stopSession() {
	if d.next == nil {
		enableWindow.Call(d.stop, 0)
	}
	if d.stopping {
		return
	}
	d.stopping = true
	d.cancel()
	d.restoreReview()
	d.resetReview()
	d.link = ""
	labelText(d.invitation, "")
	labelText(d.path, "")
	labelText(d.status, "正在结束协助…")
	enableWindow.Call(d.apply, 0)
	enableWindow.Call(d.copyBtn, 0)
}

func (d *deskWindow) consume(e event) {
	switch e.kind {
	case "end":
		d.stopSession()
		d.record(e.text)
		if d.next != nil && !d.closing {
			d.startSession(*d.next)
			return
		}
		d.ended = true
		labelText(d.status, "协助已结束")
		labelText(d.stop, "关闭")
		enableWindow.Call(d.stop, 1)
		enableWindow.Call(d.apply, 1)
	case "log":
		d.record(e.text)
	case "path":
		if !d.stopping && !d.usingUpterm {
			labelText(d.path, "端到端加密  ·  "+e.text)
		}
	case "ready":
		if d.stopping {
			return
		}
		d.link = e.text
		labelText(d.invitation, d.link)
		enableWindow.Call(d.copyBtn, 1)
		labelText(d.status, "已就绪   ·   等待请求")
		d.record("会话最长 30 分钟。默认逐条确认，仅清单内的只读检查可授权本次诊断。")
	case "granted":
		if d.stopping {
			e.revoke()
			return
		}
		d.revoke, d.grantedPeer = e.revoke, e.peer
		labelText(d.peer, e.peer)
		labelText(d.mode, "本次诊断已授权")
		user32.NewProc("ShowWindow").Call(d.restore, 5)
		d.record(e.text)
	case "request":
		if d.stopping || d.pending != nil {
			e.answer <- denyCommand
			return
		}
		d.pending = &e
		if e.scope != "" {
			enableWindow.Call(d.grant, 1)
		}
		labelText(d.status, "有新请求   ·   请确认")
		labelText(d.peer, e.peer)
		labelText(d.command, e.text)
		enableWindow.Call(d.reject, 1)
		enableWindow.Call(d.allow, 1)
		user32.NewProc("FlashWindow").Call(d.hwnd, 1)
	case "clear":
		if d.pending != nil && d.pending.answer == e.answer {
			d.resetReview()
			labelText(d.status, "已就绪   ·   等待请求")
		}
	}
}

func (d *deskWindow) click(id uintptr) {
	switch id {
	case idLegacy:
		if d.legacySelected() {
			enableWindow.Call(d.relay, 0)
			labelText(d.caution, "应用后，Upterm 中继可查看命令和结果。")
		} else {
			enableWindow.Call(d.relay, 1)
			labelText(d.caution, "仅兼容模式下，中继可查看命令和结果。")
		}
	case idApply:
		if d.closing || d.stopping && !d.ended {
			return
		}
		choice := d.settings()
		if d.ended {
			d.startSession(choice)
			return
		}
		d.next = &choice
		d.stopSession()
		labelText(d.status, "等待旧连接结束…")
		labelText(d.stop, "取消重连")
	case idLicense:
		if err := showLicenses(); err != nil {
			d.record("无法打开软件许可 " + err.Error())
		}
	case idStop:
		if d.ended {
			user32.NewProc("DestroyWindow").Call(d.hwnd)
			return
		}
		d.next = nil
		d.stopSession()
		labelText(d.status, "正在结束协助…")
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
	case idRestore:
		if d.revoke != nil {
			d.restoreReview()
			d.record("已撤销本次诊断授权，恢复逐条确认。")
		}
	case idGrant:
		request := d.pending
		if request == nil || request.scope == "" || d.stopping || d.revoke != nil {
			return
		}
		message := "即将执行  " + request.text + "\nSSH 指纹  " + request.peer +
			"\n\n允许这位协助者在本次协助中重复运行以下只读检查吗？\n\n" + request.scope +
			"\n\n其他命令仍需逐条确认。授权最长 30 分钟，可随时点击「恢复逐条确认」撤销。"
		// A nested message loop may process expiry or reconnect while the
		// confirmation is open. Never transfer a click to another request.
		result, _, _ := user32.NewProc("MessageBoxW").Call(d.hwnd, uintptr(unsafe.Pointer(wide(message))),
			uintptr(unsafe.Pointer(wide("DeskPair · 授权本次诊断"))), 0x124) // YESNO, question, No by default
		if result == 6 && d.pending == request {
			d.decide(allowDiagnostics)
		}
	case idReject:
		d.decide(denyCommand)
	case idAllow:
		d.decide(allowOnce)
	}
}

func (d *deskWindow) decide(choice decision) {
	if d.pending == nil || d.stopping {
		return
	}
	d.pending.answer <- choice
	d.resetReview()
	labelText(d.status, "已就绪   ·   等待请求")
}

func (d *deskWindow) restoreReview() {
	if d.revoke == nil {
		return
	}
	d.revoke()
	d.revoke = nil
	d.grantedPeer = ""
	labelText(d.mode, "逐条确认")
	user32.NewProc("ShowWindow").Call(d.restore, 0)
	if d.pending == nil {
		labelText(d.peer, "暂无待确认的命令")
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
		queue := d.events
		for n := len(queue); n > 0 && queue == d.events && !d.ended; n-- {
			d.consume(<-queue)
		}
		if d.closing && (d.ended || !time.Now().Before(d.closeBy)) {
			user32.NewProc("DestroyWindow").Call(hwnd)
		}
	case 0x0133, 0x0135, 0x0138: // WM_CTLCOLOREDIT, WM_CTLCOLORBTN, WM_CTLCOLORSTATIC
		setTextColor.Call(w, 0x422c19)
		if l == d.invitation || l == d.command || l == d.history || l == d.relay {
			gdi32.NewProc("SetBkColor").Call(w, 0xffffff)
			return d.paper
		}
		if l == d.status || l == d.path {
			setTextColor.Call(w, 0x98561a)
		}
		if l == d.caution || l == d.path && d.usingUpterm || l == d.mode && d.revoke != nil {
			setTextColor.Call(w, 0x273399)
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
			d.next = nil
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

func runUI(relay string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &deskWindow{ended: true}

	dpi, _, _ := user32.NewProc("GetDpiForSystem").Call()
	d.dpi = int(dpi)
	var area winRect
	user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0)
	width, height := int(area.right-area.left), int(area.bottom-area.top)
	d.dpi = min(d.dpi, (width-20)*96/windowWidth, (height-56)*96/windowHeight)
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
	box := winRect{right: int32(d.px(windowWidth)), bottom: int32(d.px(windowHeight))}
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
	labelText(d.relay, relay)
	d.startSession(connectionChoice{relay: relay})
	defer func() { d.cancel() }()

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
