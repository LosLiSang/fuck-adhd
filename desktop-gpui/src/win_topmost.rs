#[cfg(target_os = "windows")]
mod imp {
    use core::ffi::c_void;
    use std::sync::atomic::{AtomicBool, AtomicI32, AtomicIsize, Ordering};

    const HWND_TOPMOST: isize = -1;
    const HWND_NOTOPMOST: isize = -2;
    const GWL_STYLE: i32 = -16;
    const GWL_EXSTYLE: i32 = -20;
    const WS_MINIMIZEBOX: isize = 0x0002_0000;
    const WS_MAXIMIZEBOX: isize = 0x0001_0000;
    const WS_EX_TOPMOST: isize = 0x0000_0008;
    const WS_EX_TOOLWINDOW: isize = 0x0000_0080;
    const WS_EX_APPWINDOW: isize = 0x0004_0000;
    const SWP_NOSIZE: u32 = 0x0001;
    const SWP_NOMOVE: u32 = 0x0002;
    const SWP_NOACTIVATE: u32 = 0x0010;
    const SWP_FRAMECHANGED: u32 = 0x0020;
    const SWP_SHOWWINDOW: u32 = 0x0040;
    const SW_HIDE: i32 = 0;
    const SW_SHOWNOACTIVATE: i32 = 4;
    const SW_SHOW: i32 = 5;
    const SW_RESTORE: i32 = 9;
    const SM_CXSCREEN: i32 = 0;
    const MB_ICONASTERISK: u32 = 0x0000_0040;
    const WM_SETICON: u32 = 0x0080;
    const ICON_SMALL: usize = 0;
    const ICON_BIG: usize = 1;

    const ICON_32_PNG: &[u8] = include_bytes!("../assets/icon-32.png");
    const ICON_64_PNG: &[u8] = include_bytes!("../assets/icon-64.png");

    static MAIN_HWND: AtomicIsize = AtomicIsize::new(0);
    static TRAY_HWND: AtomicIsize = AtomicIsize::new(0);
    static ICON_APPLIED: AtomicBool = AtomicBool::new(false);
    static ORIG_STYLE: AtomicIsize = AtomicIsize::new(0);
    static ORIG_EXSTYLE: AtomicIsize = AtomicIsize::new(0);
    static HAS_ORIG_STYLES: AtomicBool = AtomicBool::new(false);
    static FLOATING_MODE: AtomicBool = AtomicBool::new(false);
    static LAST_FG_WAS_DESKTOP: AtomicBool = AtomicBool::new(false);
    static SAVED_HUD_X: AtomicI32 = AtomicI32::new(0);
    static SAVED_HUD_Y: AtomicI32 = AtomicI32::new(0);
    static HAS_SAVED_HUD_POS: AtomicBool = AtomicBool::new(false);
    static SAVED_FULL_X: AtomicI32 = AtomicI32::new(0);
    static SAVED_FULL_Y: AtomicI32 = AtomicI32::new(0);
    static HAS_SAVED_FULL_POS: AtomicBool = AtomicBool::new(false);

    #[repr(C)]
    struct RECT {
        left: i32,
        top: i32,
        right: i32,
        bottom: i32,
    }

    #[link(name = "user32")]
    unsafe extern "system" {
        fn EnumWindows(
            lp_enum_func: unsafe extern "system" fn(*mut c_void, isize) -> i32,
            l_param: isize,
        ) -> i32;
        fn GetWindowThreadProcessId(hwnd: *mut c_void, lpdw_process_id: *mut u32) -> u32;
        fn IsWindowVisible(hwnd: *mut c_void) -> i32;
        fn IsWindow(hwnd: *mut c_void) -> i32;
        fn IsIconic(hwnd: *mut c_void) -> i32;
        fn GetForegroundWindow() -> *mut c_void;
        fn GetActiveWindow() -> *mut c_void;
        fn SetForegroundWindow(hwnd: *mut c_void) -> i32;
        fn ShowWindow(hwnd: *mut c_void, n_cmd_show: i32) -> i32;
        fn GetWindowLongPtrW(hwnd: *mut c_void, n_index: i32) -> isize;
        fn SetWindowLongPtrW(hwnd: *mut c_void, n_index: i32, dw_new_long: isize) -> isize;
        fn GetClassNameW(hwnd: *mut c_void, lp_class_name: *mut u16, n_max_count: i32) -> i32;
        fn GetWindowRect(hwnd: *mut c_void, lp_rect: *mut RECT) -> i32;
        fn GetSystemMetrics(n_index: i32) -> i32;
        fn SetWindowPos(
            hwnd: *mut c_void,
            hwnd_insert_after: *mut c_void,
            x: i32,
            y: i32,
            cx: i32,
            cy: i32,
            flags: u32,
        ) -> i32;
        fn SendMessageW(hwnd: *mut c_void, msg: u32, w_param: usize, l_param: isize) -> isize;
        fn CreateIconFromResourceEx(
            presbits: *const u8,
            dw_res_size: u32,
            f_icon: i32,
            dw_ver: u32,
            cx_desired: i32,
            cy_desired: i32,
            flags: u32,
        ) -> *mut c_void;
        fn MessageBeep(u_type: u32) -> i32;
    }

    #[link(name = "kernel32")]
    unsafe extern "system" {
        fn GetCurrentProcessId() -> u32;
    }

    struct SearchState {
        pid: u32,
        tray_hwnd: isize,
        found: *mut c_void,
    }

    unsafe extern "system" fn enum_proc(hwnd: *mut c_void, l_param: isize) -> i32 {
        unsafe {
            let state = &mut *(l_param as *mut SearchState);
            if (hwnd as isize) == state.tray_hwnd {
                return 1;
            }
            let mut win_pid: u32 = 0;
            GetWindowThreadProcessId(hwnd, &mut win_pid);
            if win_pid == state.pid && IsWindowVisible(hwnd) != 0 {
                state.found = hwnd;
                return 0;
            }
            1
        }
    }

    pub fn register_tray_hwnd(hwnd: isize) {
        TRAY_HWND.store(hwnd, Ordering::SeqCst);
    }

    unsafe fn apply_window_icons_once(hwnd: *mut c_void) {
        if hwnd.is_null() || ICON_APPLIED.swap(true, Ordering::SeqCst) {
            return;
        }
        unsafe {
            let small_icon = CreateIconFromResourceEx(
                ICON_32_PNG.as_ptr(),
                ICON_32_PNG.len() as u32,
                1,
                0x0003_0000,
                32,
                32,
                0,
            );
            if !small_icon.is_null() {
                SendMessageW(hwnd, WM_SETICON, ICON_SMALL, small_icon as isize);
            }

            let big_icon = CreateIconFromResourceEx(
                ICON_64_PNG.as_ptr(),
                ICON_64_PNG.len() as u32,
                1,
                0x0003_0000,
                64,
                64,
                0,
            );
            if !big_icon.is_null() {
                SendMessageW(hwnd, WM_SETICON, ICON_BIG, big_icon as isize);
            }
        }
    }

    fn find_or_cached_main_window() -> *mut c_void {
        unsafe {
            let cached = MAIN_HWND.load(Ordering::SeqCst) as *mut c_void;
            if !cached.is_null() && IsWindow(cached) != 0 {
                apply_window_icons_once(cached);
                return cached;
            }

            let pid = GetCurrentProcessId();
            let tray_hwnd = TRAY_HWND.load(Ordering::SeqCst);
            let mut state = SearchState {
                pid,
                tray_hwnd,
                found: core::ptr::null_mut(),
            };
            EnumWindows(enum_proc, (&mut state as *mut SearchState) as isize);
            if !state.found.is_null() {
                MAIN_HWND.store(state.found as isize, Ordering::SeqCst);
                apply_window_icons_once(state.found);
                return state.found;
            }

            let fg = GetForegroundWindow();
            if !fg.is_null() && (fg as isize) != tray_hwnd {
                let mut fg_pid: u32 = 0;
                GetWindowThreadProcessId(fg, &mut fg_pid);
                if fg_pid == pid {
                    MAIN_HWND.store(fg as isize, Ordering::SeqCst);
                    apply_window_icons_once(fg);
                    return fg;
                }
            }

            let active = GetActiveWindow();
            if !active.is_null() && (active as isize) != tray_hwnd {
                MAIN_HWND.store(active as isize, Ordering::SeqCst);
                apply_window_icons_once(active);
                return active;
            }
            core::ptr::null_mut()
        }
    }

    pub fn capture_main_window() {
        let _ = find_or_cached_main_window();
    }

    pub fn hide_main_window() -> bool {
        unsafe {
            let hwnd = find_or_cached_main_window();
            if hwnd.is_null() {
                return false;
            }
            ShowWindow(hwnd, SW_HIDE) != 0
        }
    }

    pub fn show_main_window() -> bool {
        unsafe {
            let hwnd = find_or_cached_main_window();
            if hwnd.is_null() {
                return false;
            }
            if FLOATING_MODE.load(Ordering::SeqCst) {
                ShowWindow(hwnd, SW_SHOWNOACTIVATE);
                if IsIconic(hwnd) != 0 {
                    ShowWindow(hwnd, SW_RESTORE);
                }
                SetWindowPos(
                    hwnd,
                    HWND_TOPMOST as *mut c_void,
                    0,
                    0,
                    0,
                    0,
                    SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW,
                );
                return true;
            }
            ShowWindow(hwnd, SW_SHOW);
            if IsIconic(hwnd) != 0 {
                ShowWindow(hwnd, SW_RESTORE);
            }
            SetForegroundWindow(hwnd);
            true
        }
    }

    pub fn set_floating_widget_mode(enabled: bool) -> bool {
        unsafe {
            let hwnd = find_or_cached_main_window();
            if hwnd.is_null() {
                return false;
            }
            if !HAS_ORIG_STYLES.swap(true, Ordering::SeqCst) {
                ORIG_STYLE.store(GetWindowLongPtrW(hwnd, GWL_STYLE), Ordering::SeqCst);
                ORIG_EXSTYLE.store(GetWindowLongPtrW(hwnd, GWL_EXSTYLE), Ordering::SeqCst);
            }
            let orig_style = ORIG_STYLE.load(Ordering::SeqCst);
            let orig_ex = ORIG_EXSTYLE.load(Ordering::SeqCst);
            FLOATING_MODE.store(enabled, Ordering::SeqCst);
            LAST_FG_WAS_DESKTOP.store(false, Ordering::SeqCst);

            // Save window coordinates of the mode we are leaving
            let mut rc = RECT {
                left: 0,
                top: 0,
                right: 0,
                bottom: 0,
            };
            if GetWindowRect(hwnd, &mut rc) != 0 {
                if enabled {
                    SAVED_FULL_X.store(rc.left, Ordering::SeqCst);
                    SAVED_FULL_Y.store(rc.top, Ordering::SeqCst);
                    HAS_SAVED_FULL_POS.store(true, Ordering::SeqCst);
                } else {
                    SAVED_HUD_X.store(rc.left, Ordering::SeqCst);
                    SAVED_HUD_Y.store(rc.top, Ordering::SeqCst);
                    HAS_SAVED_HUD_POS.store(true, Ordering::SeqCst);
                }
            }

            // Hide briefly so Explorer reliably removes or restores the taskbar button.
            ShowWindow(hwnd, SW_HIDE);
            if enabled {
                let new_style = orig_style & !WS_MINIMIZEBOX & !WS_MAXIMIZEBOX;
                let new_ex = (orig_ex | WS_EX_TOOLWINDOW | WS_EX_TOPMOST) & !WS_EX_APPWINDOW;
                SetWindowLongPtrW(hwnd, GWL_STYLE, new_style);
                SetWindowLongPtrW(hwnd, GWL_EXSTYLE, new_ex);
                ShowWindow(hwnd, SW_SHOWNOACTIVATE);
                let (tx, ty) = if HAS_SAVED_HUD_POS.load(Ordering::SeqCst) {
                    (
                        SAVED_HUD_X.load(Ordering::SeqCst),
                        SAVED_HUD_Y.load(Ordering::SeqCst),
                    )
                } else {
                    let sw = GetSystemMetrics(SM_CXSCREEN);
                    ((sw - 392).max(20), 48)
                };
                SetWindowPos(
                    hwnd,
                    HWND_TOPMOST as *mut c_void,
                    tx,
                    ty,
                    0,
                    0,
                    SWP_NOSIZE | SWP_NOACTIVATE | SWP_FRAMECHANGED | SWP_SHOWWINDOW,
                );
            } else {
                let new_ex = (orig_ex & !WS_EX_TOOLWINDOW) | WS_EX_APPWINDOW;
                SetWindowLongPtrW(hwnd, GWL_STYLE, orig_style);
                SetWindowLongPtrW(hwnd, GWL_EXSTYLE, new_ex);
                ShowWindow(hwnd, SW_SHOW);
                if HAS_SAVED_FULL_POS.load(Ordering::SeqCst) {
                    let fx = SAVED_FULL_X.load(Ordering::SeqCst);
                    let fy = SAVED_FULL_Y.load(Ordering::SeqCst);
                    SetWindowPos(
                        hwnd,
                        HWND_NOTOPMOST as *mut c_void,
                        fx,
                        fy,
                        0,
                        0,
                        SWP_NOSIZE | SWP_FRAMECHANGED,
                    );
                } else {
                    SetWindowPos(
                        hwnd,
                        HWND_NOTOPMOST as *mut c_void,
                        0,
                        0,
                        0,
                        0,
                        SWP_NOMOVE | SWP_NOSIZE | SWP_FRAMECHANGED,
                    );
                }
                SetForegroundWindow(hwnd);
            }
            true
        }
    }

    pub fn ensure_floating_visible() {
        if !FLOATING_MODE.load(Ordering::SeqCst) {
            return;
        }
        unsafe {
            let hwnd = find_or_cached_main_window();
            if hwnd.is_null() {
                return;
            }
            let fg = GetForegroundWindow();
            let mut is_desktop = false;
            if !fg.is_null() {
                let mut buf = [0u16; 64];
                let n = GetClassNameW(fg, buf.as_mut_ptr(), buf.len() as i32);
                if n > 0 {
                    let cls = String::from_utf16_lossy(&buf[..n as usize]);
                    if cls == "WorkerW" || cls == "Progman" {
                        is_desktop = true;
                    }
                }
            }
            let prev_desktop = LAST_FG_WAS_DESKTOP.swap(is_desktop, Ordering::SeqCst);
            let ex = GetWindowLongPtrW(hwnd, GWL_EXSTYLE);
            let iconic = IsIconic(hwnd) != 0;
            let hidden = IsWindowVisible(hwnd) == 0;
            let lost_topmost = (ex & WS_EX_TOPMOST) == 0;
            let desktop_activated = is_desktop && !prev_desktop;

            if iconic || hidden || lost_topmost || desktop_activated {
                if iconic {
                    ShowWindow(hwnd, SW_RESTORE);
                }
                if hidden {
                    ShowWindow(hwnd, SW_SHOWNOACTIVATE);
                }
                SetWindowPos(
                    hwnd,
                    HWND_TOPMOST as *mut c_void,
                    0,
                    0,
                    0,
                    0,
                    SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW,
                );
            }
        }
    }

    pub fn set_active_window_topmost(enabled: bool) -> bool {
        unsafe {
            let hwnd = find_or_cached_main_window();
            if hwnd.is_null() {
                return false;
            }
            let insert_after = if enabled { HWND_TOPMOST } else { HWND_NOTOPMOST } as *mut c_void;
            SetWindowPos(
                hwnd,
                insert_after,
                0,
                0,
                0,
                0,
                SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE,
            ) != 0
        }
    }

    pub fn play_alert_beep() {
        unsafe {
            MessageBeep(MB_ICONASTERISK);
        }
    }
}

#[cfg(not(target_os = "windows"))]
mod imp {
    pub fn register_tray_hwnd(_hwnd: isize) {}
    pub fn capture_main_window() {}
    pub fn hide_main_window() -> bool {
        false
    }
    pub fn show_main_window() -> bool {
        false
    }
    pub fn set_active_window_topmost(_enabled: bool) -> bool {
        false
    }
    pub fn set_floating_widget_mode(_enabled: bool) -> bool {
        false
    }
    pub fn ensure_floating_visible() {}
    pub fn play_alert_beep() {}
}

pub use imp::{
    capture_main_window, ensure_floating_visible, hide_main_window, play_alert_beep,
    register_tray_hwnd, set_active_window_topmost, set_floating_widget_mode, show_main_window,
};
