#[cfg(target_os = "windows")]
mod imp {
    use core::ffi::c_void;

    const HWND_TOPMOST: isize = -1;
    const HWND_NOTOPMOST: isize = -2;
    const SWP_NOSIZE: u32 = 0x0001;
    const SWP_NOMOVE: u32 = 0x0002;
    const SWP_NOACTIVATE: u32 = 0x0010;
    const MB_ICONASTERISK: u32 = 0x0000_0040;

    #[link(name = "user32")]
    unsafe extern "system" {
        fn EnumWindows(
            lp_enum_func: unsafe extern "system" fn(*mut c_void, isize) -> i32,
            l_param: isize,
        ) -> i32;
        fn GetWindowThreadProcessId(hwnd: *mut c_void, lpdw_process_id: *mut u32) -> u32;
        fn IsWindowVisible(hwnd: *mut c_void) -> i32;
        fn GetForegroundWindow() -> *mut c_void;
        fn GetActiveWindow() -> *mut c_void;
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
        found: *mut c_void,
    }

    unsafe extern "system" fn enum_proc(hwnd: *mut c_void, l_param: isize) -> i32 {
        unsafe {
            let state = &mut *(l_param as *mut SearchState);
            let mut win_pid: u32 = 0;
            GetWindowThreadProcessId(hwnd, &mut win_pid);
            if win_pid == state.pid && IsWindowVisible(hwnd) != 0 {
                state.found = hwnd;
                return 0;
            }
            1
        }
    }

    fn find_process_window() -> *mut c_void {
        unsafe {
            let pid = GetCurrentProcessId();
            let mut state = SearchState {
                pid,
                found: core::ptr::null_mut(),
            };
            EnumWindows(enum_proc, (&mut state as *mut SearchState) as isize);
            if !state.found.is_null() {
                return state.found;
            }
            let fg = GetForegroundWindow();
            if !fg.is_null() {
                let mut fg_pid: u32 = 0;
                GetWindowThreadProcessId(fg, &mut fg_pid);
                if fg_pid == pid {
                    return fg;
                }
            }
            GetActiveWindow()
        }
    }

    pub fn set_active_window_topmost(enabled: bool) -> bool {
        unsafe {
            let hwnd = find_process_window();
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
    pub fn set_active_window_topmost(_enabled: bool) -> bool {
        false
    }

    pub fn play_alert_beep() {}
}

pub use imp::{play_alert_beep, set_active_window_topmost};
