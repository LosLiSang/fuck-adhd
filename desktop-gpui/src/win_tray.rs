#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TrayCommand {
    Show,
    ToggleHud,
    TestAlert,
    OpenAdmin,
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
    const WM_HOTKEY: u32 = 0x0312;
    const WM_USER: u32 = 0x0400;
    const WM_TRAYICON: u32 = WM_USER + 42;
    const WM_LBUTTONUP: u32 = 0x0202;
    const WM_LBUTTONDBLCLK: u32 = 0x0203;
    const WM_RBUTTONUP: u32 = 0x0205;
    const WM_CONTEXTMENU: u32 = 0x007B;

    const MOD_ALT: u32 = 0x0001;
    const MOD_CONTROL: u32 = 0x0002;
    const MOD_NOREPEAT: u32 = 0x4000;
    const VK_SPACE: u32 = 0x20;
    const HOTKEY_TOGGLE_HUD: i32 = 1;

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

    const CMD_SHOW: usize = 1001;
    const CMD_TOGGLE_HUD: usize = 1002;
    const CMD_TEST_ALERT: usize = 1003;
    const CMD_QUIT: usize = 1004;
    const CMD_OPEN_ADMIN: usize = 1005;

    const TRAY_UID: u32 = 1;
    const TRAY_ICON_PNG: &[u8] = include_bytes!("../assets/icon-32.png");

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
        fn CreateIconFromResourceEx(
            presbits: *const u8,
            dw_res_size: u32,
            f_icon: i32,
            dw_ver: u32,
            cx_desired: i32,
            cy_desired: i32,
            flags: u32,
        ) -> *mut c_void;
        fn DestroyIcon(h_icon: *mut c_void) -> i32;
        fn RegisterHotKey(hwnd: *mut c_void, id: i32, fs_modifiers: u32, vk: u32) -> i32;
        fn UnregisterHotKey(hwnd: *mut c_void, id: i32) -> i32;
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

    fn create_tray_icon_from_png() -> *mut c_void {
        unsafe {
            CreateIconFromResourceEx(
                TRAY_ICON_PNG.as_ptr(),
                TRAY_ICON_PNG.len() as u32,
                1,
                0x0003_0000,
                32,
                32,
                0,
            )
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
            let w_show = to_wide("打开 fuck-adhd");
            let w_hud = to_wide("切换悬浮 TODO (Ctrl+Alt+Space)");
            let w_admin = to_wide("🔥 提醒设置 (钉钉/邮件)");
            let w_test = to_wide("发送测试常驻通知");
            let w_quit = to_wide("退出 fuck-adhd");

            AppendMenuW(hmenu, MF_STRING, CMD_SHOW, w_show.as_ptr());
            AppendMenuW(hmenu, MF_STRING, CMD_TOGGLE_HUD, w_hud.as_ptr());
            AppendMenuW(hmenu, MF_STRING, CMD_OPEN_ADMIN, w_admin.as_ptr());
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
                CMD_OPEN_ADMIN => send_cmd(TrayCommand::OpenAdmin),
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
                WM_HOTKEY => {
                    if (w_param as i32) == HOTKEY_TOGGLE_HUD {
                        send_cmd(TrayCommand::ToggleHud);
                    }
                    0
                }
                WM_CLOSE | WM_DESTROY => {
                    UnregisterHotKey(hwnd, HOTKEY_TOGGLE_HUD);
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
            let class_name = to_wide("FuckAdhdTrayWindowClass");
            let window_name = to_wide("FuckAdhdTrayHelper");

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

            let hicon = create_tray_icon_from_png();
            if hicon.is_null() {
                eprintln!("[fuck-adhd][Tray] failed to decode tray PNG icon");
            }
            TRAY_ICON.store(hicon as isize, Ordering::SeqCst);

            let mut nid: NOTIFYICONDATAW = core::mem::zeroed();
            nid.cb_size = core::mem::size_of::<NOTIFYICONDATAW>() as u32;
            nid.h_wnd = hwnd;
            nid.u_id = TRAY_UID;
            nid.u_flags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
            nid.u_callback_message = WM_TRAYICON;
            nid.h_icon = hicon;
            nid.sz_tip = copy_tip("fuck-adhd · 眼前的事 & 随手记");
            if Shell_NotifyIconW(NIM_ADD, &mut nid) == 0 {
                eprintln!("[fuck-adhd][Tray] Shell_NotifyIconW(NIM_ADD) failed");
            }
            if RegisterHotKey(
                hwnd,
                HOTKEY_TOGGLE_HUD,
                MOD_CONTROL | MOD_ALT | MOD_NOREPEAT,
                VK_SPACE,
            ) == 0
            {
                eprintln!("[fuck-adhd][Tray] RegisterHotKey(Ctrl+Alt+Space) failed");
            }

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
