//go:build windows

package platform

import "github.com/goedui/goed/ui/platform/windows"

// Run 启动 Direct2D 宿主窗口并进入消息循环。
func Run(opts Options) error {
	// 窗口退出后把平台钩子摘干净，下一个宿主（或同一进程里的离屏用例）
	// 才不会被上一处的闭包缠住。
	defer Unbind()
	previousTitle := SetWindowTitle
	SetWindowTitle = func(title string) {
		if HWND != 0 {
			windows.SetWindowText(HWND, title)
		}
	}
	defer func() { SetWindowTitle = previousTitle }()
	// 拖出文件走 OLE DoDragDrop。不在这里挂上的话，应用层只能看到 nil。
	bindDragDrop()
	return windows.Run(windows.Options{
		Title:             opts.Title,
		Width:             opts.Width,
		Height:            opts.Height,
		Dark:              opts.Dark,
		DarkMode:          opts.DarkMode,
		NoWindowBorder:    opts.NoWindowBorder,
		SoftwareRendering: opts.SoftwareRendering,
		Icon16:            opts.Icon16,
		Icon32:            opts.Icon32,
		Paint:             opts.Paint,
		Pointer:           opts.Pointer,
		HandCursor:        opts.HandCursor,
		Cursor:            opts.Cursor,
		RightPointer:      opts.RightPointer,
		MiddlePointer:     opts.MiddlePointer,
		Key:               opts.Key,
		Wheel:             opts.Wheel,
		CtrlWheel:         opts.CtrlWheel,
		Composition:       opts.Composition,
		Caret:             opts.Caret,
		ClientHitTest:     opts.ClientHitTest,
		NoCaptionButtons:  opts.NoCaptionButtons,
		DropFiles:         opts.DropFiles,
		Close:             opts.Close,
		BindRequestFrame:  bindRequestFrame,
		SetWindowSize: func(fn func(w, h int) bool) {
			SetWindowSize = func(w, h int) bool { return requestClientSize(fn, w, h) }
		},
		GetWindowSize: func(fn func() (w, h int, ok bool)) {
			GetWindowSize = fn
		},
		ToggleMaximize: func(fn func() bool) {
			ToggleMaximize = func() bool { return requestToggleMaximize(fn) }
		},
		CloseWindow: func(fn func()) {
			CloseWindow = func() { requestClose(fn) }
		},
		UIThreadID: SetUIThread,
		BindPost: func(fn func(func())) {
			Post = fn
		},
		BindHWND: func(hwnd uintptr) {
			HWND = hwnd
		},
		FrameUpdate: func(maximized, active bool, hover, pressed int) {
			st := Frame()
			// 标题可能已被 platform.SetTitle 改过（编辑器打开文件后），
			// 这里只在还没有标题时用启动标题兜底。
			if st.Title == "" {
				st.Title = opts.Title
			}
			st.Maximized = maximized
			st.Active = active
			st.Hover = CaptionButton(hover)
			st.Pressed = CaptionButton(pressed)
			SetFrame(st)
		},
	})
}
