#[cfg(target_os = "windows")]
mod imp {
    use core::ffi::c_void;
    use std::sync::atomic::{AtomicIsize, Ordering};

    const HWND_TOPMOST: isize = -1;
    const HWND_NOTOPMOST: isize = -2;
    const SWP_NOSIZE: u32 = 0x0001;
    const SWP_NOMOVE: u32 = 0x0002;
    const SWP_NOACTIVATE: u32 = 0x0010;
    const SW_HIDE: i32 = 0;
    const SW_SHOW: i32 = 5;
    const SW_RESTORE: i32 = 9;
    const MB_ICONASTERISK: u32 = 0x0000_0040;

    static MAIN_HWND: AtomicIsize = AtomicIsize::new(0);
    static TRAY_HWND: AtomicIsize = AtomicIsize::new(0);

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
        fn SetWindowPos(
            hwnd: *mut c_void,
            hwnd_insert_after: *mut c_void,
            x: i32,
            y: i32,
            cx: i32,
            cy: i32,
            flags: u32,
        ) -> i32;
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

    fn find_or_cached_main_window() -> *mut c_void {
        unsafe {
            let cached = MAIN_HWND.load(Ordering::SeqCst) as *mut c_void;
            if !cached.is_null() && IsWindow(cached) != 0 {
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
                return state.found;
            }

            let fg = GetForegroundWindow();
            if !fg.is_null() && (fg as isize) != tray_hwnd {
                let mut fg_pid: u32 = 0;
                GetWindowThreadProcessId(fg, &mut fg_pid);
                if fg_pid == pid {
                    MAIN_HWND.store(fg as isize, Ordering::SeqCst);
                    return fg;
                }
            }

            let active = GetActiveWindow();
            if !active.is_null() && (active as isize) != tray_hwnd {
                MAIN_HWND.store(active as isize, Ordering::SeqCst);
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
            ShowWindow(hwnd, SW_SHOW);
            if IsIconic(hwnd) != 0 {
                ShowWindow(hwnd, SW_RESTORE);
            }
            SetForegroundWindow(hwnd);
            true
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
    pub fn play_alert_beep() {}
}

pub use imp::{
    capture_main_window, hide_main_window, play_alert_beep, register_tray_hwnd,
    set_active_window_topmost, show_main_window,
};
