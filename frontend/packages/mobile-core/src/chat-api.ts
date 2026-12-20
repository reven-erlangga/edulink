/** API chat grup kelas + unggah lampiran (dipakai bersama app guru & education). */
import { ApiError, gql } from './api';
import { getAccessToken } from './auth';
import { getApiConfig } from './config';

export const MAX_CHAT_FILE_BYTES = 5 * 1024 * 1024;
export const CHAT_ACCEPT =
  'image/png,image/jpeg,image/webp,image/gif,application/pdf,text/plain,text/csv,' +
  'application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document,' +
  'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,' +
  'application/vnd.openxmlformats-officedocument.presentationml.presentation,application/zip';
export const CHAT_ALLOWED_MIME = new Set(CHAT_ACCEPT.split(','));

export interface ChatRoomItem {
  id: string;
  classId: string;
  className: string;
  audience: 'parent' | 'student';
  title: string;
  childName: string | null;
  unreadCount: number;
  lastMessage: string | null;
  lastMessageAt: string | null;
}

export interface ChatAttachment {
  id: string;
  url: string;
  name: string;
  mime: string;
  size: number;
}

export interface ChatMessageItem {
  id: string;
  roomId: string;
  senderUserId: string;
  senderName: string;
  senderRole: string;
  senderPhotoUrl: string | null;
  body: string;
  createdAt: string;
  mine: boolean;
  attachments: ChatAttachment[];
}

const MESSAGE_FIELDS =
  'id roomId senderUserId senderName senderRole senderPhotoUrl body createdAt mine attachments { id url name mime size }';

let cachedMeId = '';

/** User id pemilik sesi (untuk membedakan bubble sendiri vs orang lain walau SSE datang lebih dulu). */
export async function getChatMeId(): Promise<string> {
  if (cachedMeId) return cachedMeId;
  try {
    const data = await gql<{ me: { userId: string } | null }>(getApiConfig(), `query { me { userId } }`);
    cachedMeId = data.me?.userId ?? '';
  } catch {
    cachedMeId = '';
  }
  return cachedMeId;
}

function readAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error('Gagal membaca file'));
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.readAsDataURL(file);
  });
}

/** Unggah gambar/dokumen ke /uploads/chat (maks 5 MB, divalidasi juga di server). */
export async function uploadChatAttachment(file: File): Promise<ChatAttachment> {
  if (!CHAT_ALLOWED_MIME.has(file.type)) {
    throw new ApiError('Tipe file tidak didukung (gambar, PDF, Office, ZIP, atau TXT).', 'UNSUPPORTED_FILE');
  }
  if (file.size > MAX_CHAT_FILE_BYTES) {
    throw new ApiError('Ukuran file maksimal 5 MB.', 'FILE_TOO_LARGE');
  }
  const config = getApiConfig();
  const token = await getAccessToken(config as never);
  if (!token) throw new ApiError('Sesi berakhir. Silakan masuk lagi.', 'UNAUTHENTICATED');
  const dataUrl = await readAsDataUrl(file);
  const base = config.apiUrl.replace(/\/graphql$/, '');
  const res = await fetch(`${base}/uploads/chat`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', authorization: `Bearer ${token}` },
    body: JSON.stringify({ dataUrl, name: file.name }),
  });
  if (!res.ok) {
    let message = 'Gagal mengunggah file. Coba lagi.';
    try {
      const err = (await res.json()) as { detail?: string };
      if (err?.detail) message = err.detail;
    } catch {
      /* pakai pesan bawaan */
    }
    throw new ApiError(message, 'UPLOAD_FAILED');
  }
  const data = (await res.json()) as { url: string; name: string; mime: string; size: number };
  return { id: '', url: data.url, name: data.name, mime: data.mime, size: data.size };
}

export async function getChatRooms(): Promise<ChatRoomItem[]> {
  const data = await gql<{ classChatRooms: ChatRoomItem[] }>(
    getApiConfig(),
    `query { classChatRooms { id classId className audience title childName unreadCount lastMessage lastMessageAt } }`,
  );
  return data.classChatRooms ?? [];
}

export async function getChatUnread(): Promise<number> {
  try {
    const data = await gql<{ classChatUnread: number }>(getApiConfig(), `query { classChatUnread }`);
    return data.classChatUnread ?? 0;
  } catch {
    return 0;
  }
}

export async function getChatMessages(roomId: string, before: string | null = null): Promise<ChatMessageItem[]> {
  const data = await gql<{ classChatMessages: ChatMessageItem[] }>(
    getApiConfig(),
    `query($r: ID!, $b: String) { classChatMessages(roomId: $r, before: $b) { ${MESSAGE_FIELDS} } }`,
    { r: roomId, b: before },
  );
  return data.classChatMessages ?? [];
}

export async function sendChatMessage(
  roomId: string,
  body: string,
  attachment: ChatAttachment | null = null,
): Promise<ChatMessageItem> {
  const data = await gql<{ sendClassChatMessage: ChatMessageItem }>(
    getApiConfig(),
    `mutation($r: ID!, $b: String!, $a: ChatAttachmentInput) { sendClassChatMessage(roomId: $r, body: $b, attachment: $a) { ${MESSAGE_FIELDS} } }`,
    { r: roomId, b: body, a: attachment ? { url: attachment.url, name: attachment.name, mime: attachment.mime, size: attachment.size } : null },
  );
  return data.sendClassChatMessage;
}

export async function markChatRead(roomId: string): Promise<void> {
  await gql(getApiConfig(), `mutation($r: ID!) { markClassChatRead(roomId: $r) }`, { r: roomId });
}
