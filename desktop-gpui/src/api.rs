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

#[allow(dead_code)]
#[derive(Debug, Clone, Deserialize)]
pub struct Todo {
    pub id: i64,
    pub title: String,
    pub status: String,
    pub remind_interval_min: i64,
    pub next_remind_at: Option<i64>,
    pub created_at: i64,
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
    #[serde(rename = "remindIntervalMin")]
    remind_interval_min: i64,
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
    std::env::var("FOCUS_NOTE_URL")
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

pub fn create_todo(base_url: &str, title: &str, remind_interval_min: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/todos");
    ureq::post(&url)
        .send_json(CreateTodoReq {
            title,
            remind_interval_min,
        })
        .map_err(|e| format!("POST /api/todos: {e}"))?;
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

pub fn remind_now(base_url: &str, id: i64) -> Result<(), String> {
    let url = format!("{base_url}/api/todos/{id}/remind-now");
    ureq::post(&url)
        .send_string("")
        .map_err(|e| format!("POST remind-now: {e}"))?;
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
