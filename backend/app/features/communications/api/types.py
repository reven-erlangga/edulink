from __future__ import annotations

import strawberry


@strawberry.type
class NotificationType:
    id: strawberry.ID
    title: str
    body: str
    category: str
    link: str | None
    is_read: bool
    created_at: str


@strawberry.type
class DashboardSummaryType:
    total_students: int
    total_teachers: int
    total_classes: int
    total_schools: int
    unpaid_bills_count: int
    unpaid_bills_total: int
    unread_notifications: int


@strawberry.type
class SearchHitType:
    entity: str
    id: strawberry.ID
    title: str
    subtitle: str | None


@strawberry.type
class AnnouncementGql:
    id: strawberry.ID
    title: str
    body: str
    audience: str
    is_pinned: bool
    published_at: str
    school_id: strawberry.ID | None = None
    class_id: strawberry.ID | None = None


@strawberry.type
class ChatRoomGql:
    id: strawberry.ID
    class_id: strawberry.ID
    class_name: str
    audience: str
    title: str
    child_name: str | None
    unread_count: int
    last_message: str | None
    last_message_at: str | None


@strawberry.type
class ChatAttachmentGql:
    id: strawberry.ID
    url: str
    name: str
    mime: str
    size: int


@strawberry.input
class ChatAttachmentInput:
    url: str
    name: str
    mime: str
    size: int = 0


@strawberry.type
class ChatMessageGql:
    id: strawberry.ID
    room_id: strawberry.ID
    sender_user_id: strawberry.ID
    sender_name: str
    sender_role: str
    sender_photo_url: str | None
    body: str
    created_at: str
    mine: bool
    attachments: list[ChatAttachmentGql]


@strawberry.type
class ChatRoomMemberGql:
    user_id: strawberry.ID
    name: str
    role: str
    photo_url: str | None
    joined_at: str


@strawberry.type
class ChatRoomItemGql:
    id: strawberry.ID
    room_type: str
    name: str
    title: str
    members: list[ChatRoomMemberGql]
    created_by: strawberry.ID
    created_at: str
    updated_at: str
    unread_count: int
    last_message_body: str | None
    last_message_at: str | None


@strawberry.input
class ChatMemberInput:
    user_id: strawberry.ID
    name: str | None = None


@strawberry.type
class ChatSearchHitGql:
    id: strawberry.ID
    kind: str
    room_id: strawberry.ID
    title: str
    body: str
    sender_id: strawberry.ID | None
    sender_name: str | None
    created_at: str
