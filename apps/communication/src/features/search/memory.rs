//! In-memory search gateway used by unit and feature tests. Mirrors the
//! Meilisearch adapter's org and membership filtering and term matching.

use std::collections::HashMap;
use std::sync::RwLock;

use async_trait::async_trait;

use super::domain::{SearchDoc, SearchError, SearchGateway, SearchHit};

#[derive(Default)]
pub struct MemorySearchGateway {
    docs: RwLock<HashMap<String, SearchDoc>>,
}

impl MemorySearchGateway {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn doc_count(&self) -> usize {
        self.docs.read().unwrap().len()
    }
}

#[async_trait]
impl SearchGateway for MemorySearchGateway {
    async fn ping(&self) -> Result<(), SearchError> {
        Ok(())
    }

    async fn upsert_docs(&self, docs: &[SearchDoc]) -> Result<(), SearchError> {
        let mut guard = self.docs.write().unwrap();
        for doc in docs {
            guard.insert(doc.id.clone(), doc.clone());
        }
        Ok(())
    }

    async fn delete_doc(&self, id: &str) -> Result<(), SearchError> {
        self.docs.write().unwrap().remove(id);
        Ok(())
    }

    async fn delete_room(&self, org: &str, room_id: &str) -> Result<(), SearchError> {
        self.docs
            .write()
            .unwrap()
            .retain(|_, doc| !(doc.org == org && doc.room == room_id));
        Ok(())
    }

    async fn search(
        &self,
        org: &str,
        user_id: &str,
        query: &str,
        limit: usize,
    ) -> Result<Vec<SearchHit>, SearchError> {
        let terms: Vec<String> = query
            .split_whitespace()
            .map(|t| t.to_lowercase())
            .filter(|t| !t.is_empty())
            .collect();
        if terms.is_empty() {
            return Ok(Vec::new());
        }
        let guard = self.docs.read().unwrap();
        let mut hits: Vec<SearchHit> = guard
            .values()
            .filter(|doc| doc.org == org && doc.members.iter().any(|m| m == user_id))
            .filter(|doc| {
                let haystack = format!(
                    "{} {} {} {}",
                    doc.title,
                    doc.body,
                    doc.sender_name.clone().unwrap_or_default(),
                    doc.kind
                )
                .to_lowercase();
                terms.iter().all(|term| haystack.contains(term))
            })
            .map(|doc| SearchHit::from(doc.clone()))
            .collect();
        hits.sort_by(|a, b| b.at.cmp(&a.at).then_with(|| a.id.cmp(&b.id)));
        hits.truncate(limit);
        Ok(hits)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::{TimeZone, Utc};

    fn doc(
        id: &str,
        org: &str,
        kind: &str,
        room: &str,
        members: &[&str],
        title: &str,
        body: &str,
    ) -> SearchDoc {
        SearchDoc {
            id: id.into(),
            org: org.into(),
            kind: kind.into(),
            room: room.into(),
            title: title.into(),
            body: body.into(),
            members: members.iter().map(|m| (*m).into()).collect(),
            sender_id: None,
            sender_name: Some("Alice".into()),
            at: Utc.with_ymd_and_hms(2027, 1, 1, 8, 0, 0).unwrap(),
        }
    }

    #[tokio::test]
    async fn filters_org_membership_terms_and_delete() {
        let gw = MemorySearchGateway::new();
        gw.upsert_docs(&[
            doc(
                "m1",
                "o1",
                "message",
                "r1",
                &["a", "b"],
                "Alice",
                "halo zebra",
            ),
            doc(
                "m2",
                "o2",
                "message",
                "r2",
                &["c"],
                "Carol",
                "zebra lintas org",
            ),
        ])
        .await
        .unwrap();
        assert_eq!(gw.doc_count(), 2);
        let hits = gw.search("o1", "a", "zebra", 10).await.unwrap();
        assert_eq!(hits.len(), 1);
        assert_eq!(hits[0].id, "m1");
        assert!(gw.search("o1", "c", "zebra", 10).await.unwrap().is_empty());
        assert!(gw
            .search("o1", "a", "tidakada", 10)
            .await
            .unwrap()
            .is_empty());
        assert!(gw.search("o1", "a", "   ", 10).await.unwrap().is_empty());

        gw.delete_doc("m1").await.unwrap();
        assert!(gw.search("o1", "a", "zebra", 10).await.unwrap().is_empty());

        gw.upsert_docs(&[
            doc("r1", "o1", "room", "r1", &["a"], "Grup", "anggota"),
            doc("m3", "o1", "message", "r1", &["a"], "Alice", "anggota"),
        ])
        .await
        .unwrap();
        gw.delete_room("o1", "r1").await.unwrap();
        assert!(gw
            .search("o1", "a", "anggota", 10)
            .await
            .unwrap()
            .is_empty());
    }
}
