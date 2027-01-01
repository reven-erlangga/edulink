//! Meilisearch HTTP adapter for the search gateway. Index/settings
//! provisioning is idempotent and waits for Meilisearch tasks so newly indexed
//! messages are searchable immediately (important for UI and E2E tests).

use std::time::Duration;

use async_trait::async_trait;
use reqwest::{Method, StatusCode};
use serde_json::{json, Value};
use tokio::sync::OnceCell;

use crate::config::SearchConfig;

use super::domain::{SearchDoc, SearchError, SearchGateway, SearchHit};

const FILTERABLE: [&str; 4] = ["org", "members", "kind", "room"];
const TASK_POLL_LIMIT: usize = 100;

pub struct MeiliSearchGateway {
    base: String,
    key: String,
    index: String,
    timeout: Duration,
    client: reqwest::Client,
    ready: OnceCell<()>,
}

impl MeiliSearchGateway {
    pub fn new(cfg: &SearchConfig) -> Self {
        let timeout = Duration::from_secs(cfg.timeout_secs.max(1));
        let client = reqwest::Client::builder()
            .timeout(timeout)
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());
        Self {
            base: cfg.meili_url.trim().trim_end_matches('/').to_string(),
            key: cfg.meili_key.trim().to_string(),
            index: cfg.meili_index.trim().to_string(),
            timeout,
            client,
            ready: OnceCell::new(),
        }
    }

    fn url(&self, path: &str) -> String {
        format!("{}{}", self.base, path)
    }

    fn request(&self, method: Method, path: &str) -> reqwest::RequestBuilder {
        let mut req = self
            .client
            .request(method, self.url(path))
            .timeout(self.timeout);
        if !self.key.is_empty() {
            req = req.bearer_auth(&self.key);
        }
        req
    }

    fn map_reqwest(&self, err: reqwest::Error) -> SearchError {
        if err.is_connect() || err.is_timeout() {
            SearchError::Unavailable(err.to_string())
        } else {
            SearchError::Backend(err.to_string())
        }
    }

    async fn send_json(
        &self,
        method: Method,
        path: &str,
        body: Option<Value>,
    ) -> Result<(StatusCode, Value), SearchError> {
        let mut req = self
            .request(method, path)
            .header("Accept", "application/json");
        if let Some(body) = body {
            req = req.json(&body);
        }
        let resp = req.send().await.map_err(|e| self.map_reqwest(e))?;
        let status = resp.status();
        let raw = resp.text().await.map_err(|e| self.map_reqwest(e))?;
        let value: Value = if raw.trim().is_empty() {
            Value::Null
        } else {
            serde_json::from_str(&raw).unwrap_or(Value::String(raw))
        };
        if !status.is_success() {
            let detail = value
                .get("message")
                .and_then(Value::as_str)
                .map(str::to_string)
                .unwrap_or_else(|| format!("meilisearch HTTP {status}"));
            return Err(SearchError::Backend(detail));
        }
        Ok((status, value))
    }

    async fn wait_task(&self, value: &Value) -> Result<(), SearchError> {
        let Some(uid) = value
            .get("taskUid")
            .or_else(|| value.get("uid"))
            .and_then(Value::as_u64)
        else {
            // Some endpoints (search) return no task.
            return Ok(());
        };
        for _ in 0..TASK_POLL_LIMIT {
            let (_, task) = self
                .send_json(Method::GET, &format!("/tasks/{uid}"), None)
                .await?;
            match task.get("status").and_then(Value::as_str) {
                Some("succeeded") => return Ok(()),
                Some("failed") | Some("canceled") => {
                    let msg = task
                        .get("error")
                        .and_then(|e| e.get("message"))
                        .and_then(Value::as_str)
                        .unwrap_or("meilisearch task failed");
                    return Err(SearchError::Backend(msg.to_string()));
                }
                _ => tokio::time::sleep(Duration::from_millis(25)).await,
            }
        }
        Err(SearchError::Backend("meilisearch task timed out".into()))
    }

    async fn ensure_index(&self) -> Result<(), SearchError> {
        self.ready
            .get_or_try_init(|| async {
                let path = format!("/indexes/{}", self.index);
                let req = self.request(Method::GET, &path);
                let resp = req.send().await.map_err(|e| self.map_reqwest(e))?;
                if resp.status() == StatusCode::NOT_FOUND {
                    let (_, task) = self
                        .send_json(
                            Method::POST,
                            "/indexes",
                            Some(json!({ "uid": self.index, "primaryKey": "id" })),
                        )
                        .await?;
                    self.wait_task(&task).await?;
                } else if !resp.status().is_success() {
                    let detail = resp.text().await.unwrap_or_default();
                    return Err(SearchError::Backend(format!(
                        "meilisearch index check failed: {detail}"
                    )));
                }
                let (_, task) = self
                    .send_json(
                        Method::PATCH,
                        &format!("/indexes/{}/settings", self.index),
                        Some(json!({
                            "filterableAttributes": FILTERABLE,
                            "sortableAttributes": ["at"],
                        })),
                    )
                    .await?;
                self.wait_task(&task).await?;
                Ok(())
            })
            .await
            .map(|_| ())
    }

    async fn search_docs(
        &self,
        filter: &str,
        query: &str,
        limit: usize,
    ) -> Result<Vec<SearchHit>, SearchError> {
        let (_, body) = self
            .send_json(
                Method::POST,
                &format!("/indexes/{}/search", self.index),
                Some(json!({
                    "q": query,
                    "limit": limit,
                    "filter": filter,
                })),
            )
            .await?;
        let hits = body
            .get("hits")
            .and_then(Value::as_array)
            .cloned()
            .unwrap_or_default();
        let mut out = Vec::with_capacity(hits.len());
        for hit in hits {
            let parsed: Result<SearchHit, _> = serde_json::from_value(hit);
            match parsed {
                Ok(hit) => out.push(hit),
                Err(err) => {
                    tracing::warn!(error = %err, "skipping malformed meilisearch hit");
                }
            }
        }
        Ok(out)
    }
}

fn escape_filter(raw: &str) -> String {
    raw.replace('\\', "\\\\").replace('"', "\\\"")
}

#[async_trait]
impl SearchGateway for MeiliSearchGateway {
    async fn ping(&self) -> Result<(), SearchError> {
        let resp = self
            .request(Method::GET, "/health")
            .send()
            .await
            .map_err(|e| self.map_reqwest(e))?;
        if !resp.status().is_success() {
            return Err(SearchError::Unavailable(format!(
                "meilisearch health HTTP {}",
                resp.status()
            )));
        }
        Ok(())
    }

    async fn upsert_docs(&self, docs: &[SearchDoc]) -> Result<(), SearchError> {
        if docs.is_empty() {
            return Ok(());
        }
        self.ensure_index().await?;
        let (_, task) = self
            .send_json(
                Method::POST,
                &format!("/indexes/{}/documents?primaryKey=id", self.index),
                Some(serde_json::to_value(docs).map_err(|e| SearchError::Backend(e.to_string()))?),
            )
            .await?;
        self.wait_task(&task).await
    }

    async fn delete_doc(&self, id: &str) -> Result<(), SearchError> {
        self.ensure_index().await?;
        let (_, task) = self
            .send_json(
                Method::DELETE,
                &format!("/indexes/{}/documents/{}", self.index, id),
                None,
            )
            .await?;
        self.wait_task(&task).await
    }

    async fn delete_room(&self, org: &str, room_id: &str) -> Result<(), SearchError> {
        self.ensure_index().await?;
        let filter = format!(
            "org = \"{}\" AND room = \"{}\"",
            escape_filter(org),
            escape_filter(room_id)
        );
        // Delete in batches until the room has no indexed documents left
        // (rooms can exceed the Meilisearch max result window of 1000 docs).
        loop {
            let hits = self.search_docs(&filter, "", 1000).await?;
            if hits.is_empty() {
                return Ok(());
            }
            let ids: Vec<String> = hits.into_iter().map(|h| h.id).collect();
            let (_, task) = self
                .send_json(
                    Method::POST,
                    &format!("/indexes/{}/documents/delete-batch", self.index),
                    Some(json!(ids)),
                )
                .await?;
            self.wait_task(&task).await?;
        }
    }

    async fn search(
        &self,
        org: &str,
        user_id: &str,
        query: &str,
        limit: usize,
    ) -> Result<Vec<SearchHit>, SearchError> {
        self.ensure_index().await?;
        let filter = format!(
            "org = \"{}\" AND members = \"{}\"",
            escape_filter(org),
            escape_filter(user_id)
        );
        self.search_docs(&filter, query, limit).await
    }
}

/// Gateway used when `search.meili_url` is explicitly empty: indexing is a
/// no-op and searching reports the backend as unavailable.
pub struct DisabledSearchGateway;

#[async_trait]
impl SearchGateway for DisabledSearchGateway {
    async fn ping(&self) -> Result<(), SearchError> {
        Err(SearchError::Unavailable(
            "meilisearch belum dikonfigurasi".into(),
        ))
    }

    async fn upsert_docs(&self, _docs: &[SearchDoc]) -> Result<(), SearchError> {
        Ok(())
    }

    async fn delete_doc(&self, _id: &str) -> Result<(), SearchError> {
        Ok(())
    }

    async fn delete_room(&self, _org: &str, _room_id: &str) -> Result<(), SearchError> {
        Ok(())
    }

    async fn search(
        &self,
        _org: &str,
        _user_id: &str,
        _query: &str,
        _limit: usize,
    ) -> Result<Vec<SearchHit>, SearchError> {
        Err(SearchError::Unavailable(
            "meilisearch belum dikonfigurasi".into(),
        ))
    }
}
