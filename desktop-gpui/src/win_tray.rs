#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TrayCommand {
    Show,
    ToggleHud,
    TestAlert,
    Quit,
}

#[cfg(target_os = "windows")]
mod imp {
    use core::ffi::c_void;
    use std::sync::OnceLock;
    use std::sync::atomic::{AtomicIsize, Ordering};
    use std::sync::mpsc;

    use super::TrayCommand;
    use crate::win_topmost;

    const WM_NULL: u32 = 0x0000;
    const WM_CLOSE: u32 = 0x0010;
    const WM_DESTROY: u32 = 0x0002;
    const WM_USER: u32 = 0x0400;
    const WM_TRAYICON: u32 = WM_USER + 42;
    const WM_LBUTTONUP: u32 = 0x0202;
    const WM_LBUTTONDBLCLK: u32 = 0x0203;
    const WM_RBUTTONUP: u32 = 0x0205;
    const WM_CONTEXTMENU: u32 = 0x007B;

    const NIM_ADD: u32 = 0x0000_0000;
    const NIM_DELETE: u32 = 0x0000_0002;
    const NIF_MESSAGE: u32 = 0x0000_0001;
    const NIF_ICON: u32 = 0x0000_0002;
    const NIF_TIP: u32 = 0x0000_0004;

    const MF_STRING: u32 = 0x0000_0000;
    const MF_SEPARATOR: u32 = 0x0000_0800;
    const TPM_RIGHTBUTTON: u32 = 0x0002;
    const TPM_BOTTOMALIGN: u32 = 0x0020;
    const TPM_RETURNCMD: u32 = 0x0100;

    const DIB_RGB_COLORS: u32 = 0;
    const BI_RGB: u32 = 0;

    const CMD_SHOW: usize = 1001;
    const CMD_TOGGLE_HUD: usize = 1002;
    const CMD_TEST_ALERT: usize = 1003;
    const CMD_QUIT: usize = 1004;

    const TRAY_UID: u32 = 1;

    static TRAY_TX: OnceLock<mpsc::Sender<TrayCommand>> = OnceLock::new();
    static TRAY_WND: AtomicIsize = AtomicIsize::new(0);
    static TRAY_ICON: AtomicIsize = AtomicIsize::new(0);

    #[repr(C)]
    #[derive(Clone, Copy)]
    struct POINT {
        x: i32,
        y: i32,
    }

    #[repr(C)]
    struct MSG {
        hwnd: *mut c_void,
        message: u32,
        w_param: usize,
        l_param: isize,
        time: u32,
        pt: POINT,
        l_private: u32,
    }

    type WndProc = unsafe extern "system" fn(*mut c_void, u32, usize, isize) -> isize;

    #[repr(C)]
    struct WNDCLASSW {
        style: u32,
        lpfn_wnd_proc: Option<WndProc>,
        cb_cls_extra: i32,
        cb_wnd_extra: i32,
        h_instance: *mut c_void,
        h_icon: *mut c_void,
        h_cursor: *mut c_void,
        hbr_background: *mut c_void,
        lpsz_menu_name: *const u16,
        lpsz_class_name: *const u16,
    }

    #[repr(C)]
    struct NOTIFYICONDATAW {
        cb_size: u32,
        h_wnd: *mut c_void,
        u_id: u32,
        u_flags: u32,
        u_callback_message: u32,
        h_icon: *mut c_void,
        sz_tip: [u16; 128],
        dw_state: u32,
        dw_state_mask: u32,
        sz_info: [u16; 256],
        u_timeout_or_version: u32,
        sz_info_title: [u16; 64],
        dw_info_flags: u32,
        guid_item: [u8; 16],
        h_balloon_icon: *mut c_void,
    }

    #[repr(C)]
    struct BITMAPINFOHEADER {
        bi_size: u32,
        bi_width: i32,
        bi_height: i32,
        bi_planes: u16,
        bi_bit_count: u16,
        bi_compression: u32,
        bi_size_image: u32,
        bi_x_pels_per_meter: i32,
        bi_y_pels_per_meter: i32,
        bi_clr_used: u32,
        bi_clr_important: u32,
    }

    #[repr(C)]
    struct ICONINFO {
        f_icon: i32,
        x_hotspot: u32,
        y_hotspot: u32,
        hbm_mask: *mut c_void,
        hbm_color: *mut c_void,
    }

    #[link(name = "kernel32")]
    unsafe extern "system" {
        fn GetModuleHandleW(lp_module_name: *const u16) -> *mut c_void;
    }

    #[link(name = "user32")]
    unsafe extern "system" {
        fn RegisterClassW(lp_wnd_class: *const WNDCLASSW) -> u16;
        fn CreateWindowExW(
            dw_ex_style: u32,
            lp_class_name: *const u16,
            lp_window_name: *const u16,
            dw_style: u32,
            x: i32,
            y: i32,
            n_width: i32,
            n_height: i32,
            h_wnd_parent: *mut c_void,
            h_menu: *mut c_void,
            h_instance: *mut c_void,
            lp_param: *mut c_void,
        ) -> *mut c_void;
        fn DefWindowProcW(hwnd: *mut c_void, msg: u32, w_param: usize, l_param: isize) -> isize;
        fn GetMessageW(
            lp_msg: *mut MSG,
            h_wnd: *mut c_void,
            w_msg_filter_min: u32,
            w_msg_filter_max: u32,
        ) -> i32;
        fn TranslateMessage(lp_msg: *const MSG) -> i32;
        fn DispatchMessageW(lp_msg: *const MSG) -> isize;
        fn PostMessageW(hwnd: *mut c_void, msg: u32, w_param: usize, l_param: isize) -> i32;
        fn PostQuitMessage(n_exit_code: i32);
        fn SetForegroundWindow(hwnd: *mut c_void) -> i32;
        fn GetCursorPos(lp_point: *mut POINT) -> i32;
        fn CreatePopupMenu() -> *mut c_void;
        fn AppendMenuW(
            h_menu: *mut c_void,
            u_flags: u32,
            u_id_new_item: usize,
            lp_new_item: *const u16,
        ) -> i32;
        fn TrackPopupMenu(
            h_menu: *mut c_void,
            u_flags: u32,
            x: i32,
            y: i32,
            n_reserved: i32,
            h_wnd: *mut c_void,
            prc_rect: *const c_void,
        ) -> i32;
        fn DestroyMenu(h_menu: *mut c_void) -> i32;
        fn CreateIconIndirect(piconinfo: *const ICONINFO) -> *mut c_void;
        fn DestroyIcon(h_icon: *mut c_void) -> i32;
        fn GetDC(hwnd: *mut c_void) -> *mut c_void;
        fn ReleaseDC(hwnd: *mut c_void, hdc: *mut c_void) -> i32;
    }

    #[link(name = "gdi32")]
    unsafe extern "system" {
        fn CreateDIBSection(
            hdc: *mut c_void,
            pbmi: *const BITMAPINFOHEADER,
            usage: u32,
            ppv_bits: *mut *mut c_void,
            h_section: *mut c_void,
            offset: u32,
        ) -> *mut c_void;
        fn CreateBitmap(
            n_width: i32,
            n_height: i32,
            n_planes: u32,
            n_bit_count: u32,
            lp_bits: *const c_void,
        ) -> *mut c_void;
        fn DeleteObject(ho: *mut c_void) -> i32;
    }

    #[link(name = "shell32")]
    unsafe extern "system" {
        fn Shell_NotifyIconW(dw_message: u32, lp_data: *mut NOTIFYICONDATAW) -> i32;
    }

    fn to_wide(s: &str) -> Vec<u16> {
        s.encode_utf16().chain(std::iter::once(0)).collect()
    }

    fn copy_tip(tip: &str) -> [u16; 128] {
        let mut buf = [0u16; 128];
        for (i, ch) in tip.encode_utf16().take(127).enumerate() {
            buf[i] = ch;
        }
        buf
    }

    fn in_rect(x: i32, y: i32, rx: i32, ry: i32, rw: i32, rh: i32) -> bool {
        x >= rx && x < rx + rw && y >= ry && y < ry + rh
    }

    fn create_neobrutal_tray_icon() -> *mut c_void {
        const SIZE: i32 = 32;
        unsafe {
            let hdc = GetDC(core::ptr::null_mut());
            let bmi = BITMAPINFOHEADER {
                bi_size: core::mem::size_of::<BITMAPINFOHEADER>() as u32,
                bi_width: SIZE,
                bi_height: -SIZE, // top-down BGRA
                bi_planes: 1,
                bi_bit_count: 32,
                bi_compression: BI_RGB,
                bi_size_image: 0,
                bi_x_pels_per_meter: 0,
                bi_y_pels_per_meter: 0,
                bi_clr_used: 0,
                bi_clr_important: 0,
            };
            let mut bits: *mut c_void = core::ptr::null_mut();
            let hbm_color = CreateDIBSection(
                hdc,
                &bmi,
                DIB_RGB_COLORS,
                &mut bits,
                core::ptr::null_mut(),
                0,
            );
            ReleaseDC(core::ptr::null_mut(), hdc);
            if hbm_color.is_null() || bits.is_null() {
                return core::ptr::null_mut();
            }

            let pixels = core::slice::from_raw_parts_mut(bits as *mut u8, (SIZE * SIZE * 4) as usize);
            for y in 0..SIZE {
                for x in 0..SIZE {
                    // BGRA
                    let mut b = 255u8;
                    let mut g = 255u8;
                    let mut r = 255u8;

                    // Outer black border (3px)
                    if x < 3 || x >= SIZE - 3 || y < 3 || y >= SIZE - 3 {
                        b = 0;
                        g = 0;
                        r = 0;
                    }
                    // Acid lime square top-left
                    if in_rect(x, y, 6, 6, 9, 9) {
                        let border = x < 8 || x >= 13 || y < 8 || y >= 13;
                        if border {
                            b = 0;
                            g = 0;
                            r = 0;
                        } else {
                            b = 0;
                            g = 255;
                            r = 200;
                        }
                    }
                    // Top-right black line
                    if in_rect(x, y, 17, 6, 9, 4) {
                        b = 0;
                        g = 0;
                        r = 0;
                    }
                    // Hot pink pill
                    if in_rect(x, y, 17, 12, 8, 3) {
                        b = 107;
                        g = 45;
                        r = 255;
                    }
                    // Cyan bottom bar
                    if in_rect(x, y, 6, 18, 20, 4) {
                        b = 255;
                        g = 212;
                        r = 0;
                    }
                    // Bottom black line
                    if in_rect(x, y, 6, 24, 15, 2) {
                        b = 0;
                        g = 0;
                        r = 0;
                    }

                    let idx = ((y * SIZE + x) * 4) as usize;
                    pixels[idx] = b;
                    pixels[idx + 1] = g;
                    pixels[idx + 2] = r;
                    pixels[idx + 3] = 255;
                }
            }

            let mask_bits = [0u8; (32 * 32 / 8) as usize];
            let hbm_mask = CreateBitmap(SIZE, SIZE, 1, 1, mask_bits.as_ptr() as *const c_void);

            let info = ICONINFO {
                f_icon: 1,
                x_hotspot: 0,
                y_hotspot: 0,
                hbm_mask,
                hbm_color,
            };
            let hicon = CreateIconIndirect(&info);
            if !hbm_mask.is_null() {
                DeleteObject(hbm_mask);
            }
            DeleteObject(hbm_color);
            hicon
        }
    }

    fn send_cmd(cmd: TrayCommand) {
        if let Some(tx) = TRAY_TX.get() {
            let _ = tx.send(cmd);
        }
    }

    unsafe fn show_context_menu(hwnd: *mut c_void) {
        unsafe {
            SetForegroundWindow(hwnd);
            let mut pt = POINT { x: 0, y: 0 };
            GetCursorPos(&mut pt);
            let hmenu = CreatePopupMenu();
            if hmenu.is_null() {
                return;
            }
            let w_show = to_wide("打开 FocusNote");
            let w_hud = to_wide("切换悬浮 TODO");
            let w_test = to_wide("发送测试常驻通知");
            let w_quit = to_wide("退出 FocusNote");

            AppendMenuW(hmenu, MF_STRING, CMD_SHOW, w_show.as_ptr());
            AppendMenuW(hmenu, MF_STRING, CMD_TOGGLE_HUD, w_hud.as_ptr());
            AppendMenuW(hmenu, MF_STRING, CMD_TEST_ALERT, w_test.as_ptr());
            AppendMenuW(hmenu, MF_SEPARATOR, 0, core::ptr::null());
            AppendMenuW(hmenu, MF_STRING, CMD_QUIT, w_quit.as_ptr());

            let chosen = TrackPopupMenu(
                hmenu,
                TPM_RETURNCMD | TPM_RIGHTBUTTON | TPM_BOTTOMALIGN,
                pt.x,
                pt.y,
                0,
                hwnd,
                core::ptr::null(),
            );
            PostMessageW(hwnd, WM_NULL, 0, 0);
            DestroyMenu(hmenu);

            match chosen as usize {
                CMD_SHOW => send_cmd(TrayCommand::Show),
                CMD_TOGGLE_HUD => send_cmd(TrayCommand::ToggleHud),
                CMD_TEST_ALERT => send_cmd(TrayCommand::TestAlert),
                CMD_QUIT => send_cmd(TrayCommand::Quit),
                _ => {}
            }
        }
    }

    unsafe extern "system" fn tray_wnd_proc(
        hwnd: *mut c_void,
        msg: u32,
        w_param: usize,
        l_param: isize,
    ) -> isize {
        unsafe {
            match msg {
                WM_TRAYICON => {
                    let event = (l_param as u32) & 0xFFFF;
                    match event {
                        WM_LBUTTONUP | WM_LBUTTONDBLCLK => send_cmd(TrayCommand::Show),
                        WM_RBUTTONUP | WM_CONTEXTMENU => show_context_menu(hwnd),
                        _ => {}
                    }
                    0
                }
                WM_CLOSE => {
                    remove_tray_icon_only(hwnd);
                    PostQuitMessage(0);
                    0
                }
                WM_DESTROY => {
                    remove_tray_icon_only(hwnd);
                    PostQuitMessage(0);
                    0
                }
                _ => DefWindowProcW(hwnd, msg, w_param, l_param),
            }
        }
    }

    unsafe fn remove_tray_icon_only(hwnd: *mut c_void) {
        unsafe {
            let mut nid: NOTIFYICONDATAW = core::mem::zeroed();
            nid.cb_size = core::mem::size_of::<NOTIFYICONDATAW>() as u32;
            nid.h_wnd = hwnd;
            nid.u_id = TRAY_UID;
            Shell_NotifyIconW(NIM_DELETE, &mut nid);

            let icon = TRAY_ICON.swap(0, Ordering::SeqCst) as *mut c_void;
            if !icon.is_null() {
                DestroyIcon(icon);
            }
        }
    }

    pub fn spawn_tray() -> mpsc::Receiver<TrayCommand> {
        let (tx, rx) = mpsc::channel();
        let _ = TRAY_TX.set(tx);

        std::thread::spawn(|| unsafe {
            let h_instance = GetModuleHandleW(core::ptr::null());
            let class_name = to_wide("FocusNoteTrayWindowClass");
            let window_name = to_wide("FocusNoteTrayHelper");

            let wc = WNDCLASSW {
                style: 0,
                lpfn_wnd_proc: Some(tray_wnd_proc),
                cb_cls_extra: 0,
                cb_wnd_extra: 0,
                h_instance,
                h_icon: core::ptr::null_mut(),
                h_cursor: core::ptr::null_mut(),
                hbr_background: core::ptr::null_mut(),
                lpsz_menu_name: core::ptr::null(),
                lpsz_class_name: class_name.as_ptr(),
            };
            RegisterClassW(&wc);

            let hwnd = CreateWindowExW(
                0,
                class_name.as_ptr(),
                window_name.as_ptr(),
                0,
                0,
                0,
                0,
                0,
                core::ptr::null_mut(),
                core::ptr::null_mut(),
                h_instance,
                core::ptr::null_mut(),
            );
            if hwnd.is_null() {
                return;
            }
            TRAY_WND.store(hwnd as isize, Ordering::SeqCst);
            win_topmost::register_tray_hwnd(hwnd as isize);

            let hicon = create_neobrutal_tray_icon();
            TRAY_ICON.store(hicon as isize, Ordering::SeqCst);

            let mut nid: NOTIFYICONDATAW = core::mem::zeroed();
            nid.cb_size = core::mem::size_of::<NOTIFYICONDATAW>() as u32;
            nid.h_wnd = hwnd;
            nid.u_id = TRAY_UID;
            nid.u_flags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
            nid.u_callback_message = WM_TRAYICON;
            nid.h_icon = hicon;
            nid.sz_tip = copy_tip("FocusNote · 眼前的事 & 随手记");
            Shell_NotifyIconW(NIM_ADD, &mut nid);

            let mut msg: MSG = core::mem::zeroed();
            while GetMessageW(&mut msg, core::ptr::null_mut(), 0, 0) > 0 {
                TranslateMessage(&msg);
                DispatchMessageW(&msg);
            }
        });

        rx
    }

    pub fn remove_tray_icon() {
        let hwnd = TRAY_WND.swap(0, Ordering::SeqCst) as *mut c_void;
        if !hwnd.is_null() {
            unsafe {
                remove_tray_icon_only(hwnd);
                PostMessageW(hwnd, WM_CLOSE, 0, 0);
            }
        }
    }
}

#[cfg(not(target_os = "windows"))]
mod imp {
    use std::sync::mpsc;
    use super::TrayCommand;

    pub fn spawn_tray() -> mpsc::Receiver<TrayCommand> {
        let (_tx, rx) = mpsc::channel();
        rx
    }

    pub fn remove_tray_icon() {}
}

pub use imp::{remove_tray_icon, spawn_tray};
