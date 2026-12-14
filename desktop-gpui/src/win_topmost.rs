#[cfg(target_os = "windows")]
mod imp {
    use core::ffi::c_void;

    const HWND_TOPMOST: isize = -1;
    const HWND_NOTOPMOST: isize = -2;
    const SWP_NOSIZE: u32 = 0x0001;
    const SWP_NOMOVE: u32 = 0x0002;
    const SWP_NOACTIVATE: u32 = 0x0010;

    #[link(name = "user32")]
    unsafe extern "system" {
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
    }

    pub fn set_active_window_topmost(enabled: bool) -> bool {
        unsafe {
            let hwnd = GetActiveWindow();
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
}

#[cfg(not(target_os = "windows"))]
mod imp {
    pub fn set_active_window_topmost(_enabled: bool) -> bool {
        false
    }
}

pub use imp::set_active_window_topmost;
