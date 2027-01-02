//! Chat domain entities. Storage collections and document fields use
//! one-syllable names (`room`, `msg`, `read`; `_id`, `org`, `room`, `by`,
//! `text`, `att`, `at`, `mem`, ...) while the application layer stays readable.

use chrono::{DateTime, Utc};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum RoomType {
    Direct,
    Group,
}

impl RoomType {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Direct => "direct",
            Self::Group => "group",
        }
    }

    pub fn parse(raw: &str) -> Option<Self> {
        match raw.trim().to_lowercase().as_str() {
            "direct" => Some(Self::Direct),
            "group" => Some(Self::Group),
            _ => None,
        }
    }
}

/// A room participant snapshot. Field `id` is the user UUID; `pic` is the
/// optional photo URL.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Member {
    pub id: String,
    pub name: String,
    pub role: String,
    pub pic: Option<String>,
    pub at: DateTime<Utc>,
}

/// Preview of the newest message stored on the room document as `last`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct LastMessage {
    pub id: String,
    pub by: String,
    pub name: String,
    pub text: String,
    pub at: DateTime<Utc>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Room {
    pub id: String,
    pub org: String,
    pub room_type: RoomType,
    pub name: String,
    /// Unique direct-room key (`d:<min>:<max>`), absent for group rooms.
    pub key: Option<String>,
    pub mem: Vec<Member>,
    /// Creator user id.
    pub by: String,
    pub at: DateTime<Utc>,
    pub upd: DateTime<Utc>,
    pub last: Option<LastMessage>,
}

impl Room {
    pub fn has_member(&self, user_id: &str) -> bool {
        self.mem.iter().any(|m| m.id == user_id)
    }

    pub fn member(&self, user_id: &str) -> Option<&Member> {
        self.mem.iter().find(|m| m.id == user_id)
    }

    pub fn other_member(&self, user_id: &str) -> Option<&Member> {
        self.mem.iter().find(|m| m.id != user_id)
    }

    pub fn is_owner(&self, user_id: &str) -> bool {
        self.by == user_id
    }
}

/// Attachment metadata embedded in `msg.att`. These documents are metadata
/// only; binary upload/storage belongs to the asset service.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Attachment {
    pub id: String,
    /// Asset code (`AST-...`) when the attachment is backed by apps/asset.
    /// Legacy URL-only attachments leave this empty.
    pub code: Option<String>,
    pub url: String,
    pub name: String,
    pub mime: String,
    pub size: i64,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Message {
    pub id: String,
    pub org: String,
    pub room: String,
    /// Sender user id.
    pub by: String,
    pub name: String,
    pub role: String,
    pub pic: Option<String>,
    pub text: String,
    pub att: Vec<Attachment>,
    pub at: DateTime<Utc>,
    pub del: Option<DateTime<Utc>>,
}

impl Message {
    pub fn preview_text(&self) -> String {
        let trimmed = self.text.trim();
        if !trimmed.is_empty() {
            return trimmed.chars().take(120).collect();
        }
        if self.att.iter().any(|a| a.mime.starts_with("image/")) {
            "[Gambar]".to_string()
        } else if !self.att.is_empty() {
            "[Lampiran]".to_string()
        } else {
            String::new()
        }
    }

    pub fn to_last(&self) -> LastMessage {
        LastMessage {
            id: self.id.clone(),
            by: self.by.clone(),
            name: self.name.clone(),
            text: self.preview_text(),
            at: self.at,
        }
    }
}

/// Per-room per-user read marker. Stored in `read` with `_id` set to
/// `<room>:<user>`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ReadState {
    pub id: String,
    pub org: String,
    pub room: String,
    pub by: String,
    pub at: DateTime<Utc>,
}

impl ReadState {
    pub fn key(room: &str, user: &str) -> String {
        format!("{room}:{user}")
    }
}

/// Direct-room uniqueness key, order-independent for the two participants.
pub fn direct_key(user_a: &str, user_b: &str) -> String {
    if user_a <= user_b {
        format!("d:{user_a}:{user_b}")
    } else {
        format!("d:{user_b}:{user_a}")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn room_type_round_trips() {
        assert_eq!(RoomType::parse("direct"), Some(RoomType::Direct));
        assert_eq!(RoomType::parse(" GROUP "), Some(RoomType::Group));
        assert_eq!(RoomType::parse("channel"), None);
        assert_eq!(RoomType::Direct.as_str(), "direct");
    }

    #[test]
    fn direct_key_is_order_independent() {
        assert_eq!(direct_key("a", "b"), direct_key("b", "a"));
        assert_eq!(direct_key("a", "b"), "d:a:b");
        assert_ne!(direct_key("a", "b"), direct_key("a", "c"));
    }

    #[test]
    fn message_preview_and_last_conversion() {
        let now = Utc::now();
        let mut msg = Message {
            id: "m1".into(),
            org: "o1".into(),
            room: "r1".into(),
            by: "u1".into(),
            name: "Budi".into(),
            role: "teacher".into(),
            pic: None,
            text: "  halo  ".into(),
            att: vec![],
            at: now,
            del: None,
        };
        assert_eq!(msg.preview_text(), "halo");
        let last = msg.to_last();
        assert_eq!(last.id, "m1");
        assert_eq!(last.text, "halo");

        msg.text = "   ".into();
        assert_eq!(msg.preview_text(), "");
        msg.att.push(Attachment {
            id: "a1".into(),
            code: None,
            url: "https://x/a.png".into(),
            name: "a.png".into(),
            mime: "image/png".into(),
            size: 10,
        });
        assert_eq!(msg.preview_text(), "[Gambar]");
        msg.att[0].mime = "application/pdf".into();
        assert_eq!(msg.preview_text(), "[Lampiran]");
    }

    #[test]
    fn room_membership_helpers() {
        let now = Utc::now();
        let room = Room {
            id: "r1".into(),
            org: "o1".into(),
            room_type: RoomType::Direct,
            name: String::new(),
            key: Some("d:a:b".into()),
            mem: vec![
                Member {
                    id: "a".into(),
                    name: "A".into(),
                    role: "teacher".into(),
                    pic: None,
                    at: now,
                },
                Member {
                    id: "b".into(),
                    name: "B".into(),
                    role: "student".into(),
                    pic: None,
                    at: now,
                },
            ],
            by: "a".into(),
            at: now,
            upd: now,
            last: None,
        };
        assert!(room.has_member("a"));
        assert!(!room.has_member("c"));
        assert_eq!(room.other_member("a").unwrap().id, "b");
        assert_eq!(room.member("b").unwrap().name, "B");
        assert!(room.is_owner("a"));
        assert!(!room.is_owner("b"));
    }
}
