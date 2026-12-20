use std::io::{BufRead, BufReader};
use std::sync::mpsc;
use std::time::Duration;

use serde::{Deserialize, Serialize};

#[allow(dead_code)]
#[derive(Debug, Clone, Deserialize)]
pub struct Syndication {
    pub id: i64,
    pub memo_id: i64,
    pub platform: String,
    pub status: String,
    pub remote_url: String,
    pub error: String,
}

#[allow(dead_code)]
#[derive(Debug, Clone, Deserialize)]
pub struct Memo {
    pub id: i64,
    pub content: String,
    pub created_at: i64,
    pub updated_at: i64,
    #[serde(default)]
    pub syndications: Vec<Syndication>,
}

fn default_round() -> i64 {
    1
}

fn default_true() -> bool {
    true
}

#[allow(dead_code)]
#[derive(Debug, Clone, Deserialize)]
pub struct Todo {
    pub id: i64,
    pub title: String,
    pub status: String,
    pub remind_interval_min: i64,
    #[serde(default)]
    pub backoff_enabled: bool,
    #[serde(default)]
    pub is_important: bool,
    #[serde(default = "default_true")]
    pub is_urgent: bool,
    #[serde(default)]
    pub due_at: Option<i64>,
    #[serde(default)]
    pub remind_count: i64,
    #[serde(default = "default_round")]
    pub round: i64,
    #[serde(default)]
    pub stage_note: String,
    pub next_remind_at: Option<i64>,
    pub created_at: i64,
}

#[derive(Debug, Clone)]
pub struct SseReminder {
    pub todo_id: Option<i64>,
    pub title: String,
    pub body: String,
}

#[derive(Debug, Deserialize)]
struct SseWireEvent {
    #[serde(rename = "type")]
    kind: String,
    #[serde(rename = "todoId")]
    todo_id: Option<i64>,
    title: Option<String>,
    body: Option<String>,
}

#[derive(Debug, Deserialize)]
struct TodosResp {
    todos: Vec<Todo>,
}

#[derive(Debug, Deserialize)]
struct MemosResp {
    memos: Vec<Memo>,
}

#[derive(Debug, Serialize)]
struct CreateTodoReq<'a> {
    title: &'a str,
    #[serde(rename = "isImportant")]
    is_important: bool,
    #[serde(rename = "isUrgent")]
    is_urgent: bool,
    #[serde(rename = "dueAt", skip_serializing_if = "Option::is_none")]
    due_at: Option<i64>,
}

#[derive(Debug, Serialize)]
struct SnoozeReq {
    minutes: i64,
}

#[derive(Debug, Serialize)]
struct CreateMemoReq<'a> {
    content: &'a str,
}

#[derive(Debug, Serialize)]
struct SyndicateReq<'a> {
    platforms: &'a [&'a str],
}

pub fn default_base_url() -> String {
    std::env::var("FUCK_ADHD_URL")
        .or_else(|_| std::env::var("FOCUS_NOTE_URL"))
        .ok()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "http://localhost:3456".to_string())
        .trim_end_matches('/')
        .to_string()
}

pub fn fetch_todos(base_url: &str) -> Result<Vec<Todo>, String> {
    let url = format!("{base_url}/api/todos");
    let resp: TodosResp = ureq::get(&url)
        .call()
        .map_err(|e| format!("GET /api/todos: {e}"))?
        .into_json()
        .map_err(|e| format!("decode todos: {e}"))?;
    Ok(resp.todos)
}

pub fn create_todo(
    base_url: &str,
    title: &str,
    is_important: bool,
    is_urgent: bool,
    due_at: Option<i64>,
) -> Result<(), String> {
    let url = format!("{base_url}/api/todos");
    ureq::post(&url)
        .send_json(CreateTodoReq {
            title,
            is_important,
            is_urgent: if due_at.is_some() { true } else { is_urgent },
            due_at,
        })
        .map_err(|e| format!("POST /api/todos: {e}"))?;
    Ok(())
}

pub fn update_todo(
    base_url: &str,
    id: i64,
    title: &str,
    is_important: bool,
    is_urgent: bool,
    due_at: Option<i64>,
    clear_due_at: bool,
) -> Result<(), String> {
    let url = format!("{base_url}/api/todos/{id}");
    let mut payload = serde_json::Map::new();
    payload.insert("title".to_string(), serde_json::json!(title));
    payload.insert("isImportant".to_string(), serde_json::json!(is_important));
    payload.insert(
        "isUrgent".to_string(),
        serde_json::json!(if due_at.is_some() { true } else { is_urgent }),
    );
    if clear_due_at {
        payload.insert("clearDueAt".to_string(), serde_json::json!(true));
    } else if let Some(ms) = due_at {
        payload.insert("dueAt".to_string(), serde_json::json!(ms));
    }
    ureq::request("PATCH", &url)
        .send_json(serde_json::Value::Object(payload))
        .map_err(|e| format!("PATCH /api/todos/{id}: {e}"))?;
    Ok(())
}

pub fn complete_todo(base_url: &str, id: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/todos/{id}/done");
    ureq::post(&url)
        .send_string("")
        .map_err(|e| format!("POST done: {e}"))?;
    Ok(())
}

pub fn snooze_todo(base_url: &str, id: i64, minutes: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/todos/{id}/snooze");
    ureq::post(&url)
        .send_json(SnoozeReq { minutes })
        .map_err(|e| format!("POST snooze: {e}"))?;
    Ok(())
}

pub fn next_round_todo(base_url: &str, id: i64, note: &str, after_minutes: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/todos/{id}/next-round");
    ureq::post(&url)
        .send_json(serde_json::json!({
            "note": note,
            "afterMinutes": after_minutes,
        }))
        .map_err(|e| format!("POST next-round: {e}"))?;
    Ok(())
}

#[allow(dead_code)]
pub fn remind_now(base_url: &str, id: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/todos/{id}/remind-now");
    ureq::post(&url)
        .send_string("")
        .map_err(|e| format!("POST remind-now: {e}"))?;
    Ok(())
}

pub fn fetch_bomb_armed(base_url: &str) -> (bool, bool) {
    let url = format!("{base_url}/api/settings/channels");
    let Ok(resp) = ureq::get(&url).call() else {
        return (false, false);
    };
    let Ok(val) = resp.into_json::<serde_json::Value>() else {
        return (false, false);
    };
    let ch = val.get("channels").unwrap_or(&val);
    let ding = ch
        .get("dingtalk")
        .and_then(|d| d.get("enabled"))
        .and_then(|v| v.as_bool())
        .unwrap_or(false);
    let email = ch
        .get("email")
        .and_then(|e| e.get("enabled"))
        .and_then(|v| v.as_bool())
        .unwrap_or(false);
    (ding, email)
}

pub fn test_channels(base_url: &str) -> Result<(), String> {
    let url = format!("{base_url}/api/settings/channels/test");
    ureq::post(&url)
        .send_json(serde_json::json!({}))
        .map_err(|e| format!("POST channels/test: {e}"))?;
    Ok(())
}

pub fn delete_todo(base_url: &str, id: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/todos/{id}");
    ureq::delete(&url)
        .call()
        .map_err(|e| format!("DELETE todo: {e}"))?;
    Ok(())
}

pub fn fetch_memos(base_url: &str) -> Result<Vec<Memo>, String> {
    let url = format!("{base_url}/api/memos");
    let resp: MemosResp = ureq::get(&url)
        .call()
        .map_err(|e| format!("GET /api/memos: {e}"))?
        .into_json()
        .map_err(|e| format!("decode memos: {e}"))?;
    Ok(resp.memos)
}

pub fn create_memo(base_url: &str, content: &str) -> Result<(), String> {
    let url = format!("{base_url}/api/memos");
    ureq::post(&url)
        .send_json(CreateMemoReq { content })
        .map_err(|e| format!("POST /api/memos: {e}"))?;
    Ok(())
}

pub fn syndicate_memo(base_url: &str, id: i64, platforms: &[&str]) -> Result<(), String> {
    let url = format!("{base_url}/api/memos/{id}/syndicate");
    ureq::post(&url)
        .send_json(SyndicateReq { platforms })
        .map_err(|e| format!("POST syndicate: {e}"))?;
    Ok(())
}

pub fn delete_memo(base_url: &str, id: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/memos/{id}");
    ureq::delete(&url)
        .call()
        .map_err(|e| format!("DELETE memo: {e}"))?;
    Ok(())
}

pub fn spawn_sse_listener(base_url: String) -> mpsc::Receiver<SseReminder> {
    let (tx, rx) = mpsc::channel();
    std::thread::spawn(move || {
        let agent = ureq::AgentBuilder::new()
            .timeout_connect(Duration::from_secs(5))
            .build();
        let events_url = format!("{base_url}/api/events");

        loop {
            match agent.get(&events_url).call() {
                Ok(resp) => {
                    let reader = BufReader::new(resp.into_reader());
                    for line_res in reader.lines() {
                        match line_res {
                            Ok(line) => {
                                if let Some(json_str) = line.strip_prefix("data: ")
                                    && let Ok(evt) = serde_json::from_str::<SseWireEvent>(json_str)
                                    && evt.kind == "reminder"
                                {
                                    let reminder = SseReminder {
                                        todo_id: evt.todo_id,
                                        title: evt.title.unwrap_or_else(|| "提醒".to_string()),
                                        body: evt.body.unwrap_or_default(),
                                    };
                                    if tx.send(reminder).is_err() {
                                        return;
                                    }
                                }
                            }
                            Err(_) => break,
                        }
                    }
                }
                Err(_) => {}
            }
            std::thread::sleep(Duration::from_secs(3));
        }
    });
    rx
}
