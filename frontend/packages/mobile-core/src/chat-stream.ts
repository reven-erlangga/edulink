/** Klien SSE chat realtime (fetch stream + Bearer, reconnect otomatis). */
import { getAccessToken, type HydraConfig } from './auth';
import type { ApiConfig } from './api';
import type { ChatAttachment } from './chat-api';

export interface ChatEvent {
  type: string;
  room_id?: string;
  id?: string;
  sender_user_id?: string;
  sender_name?: string;
  sender_role?: string;
  sender_photo_url?: string | null;
  body?: string;
  created_at?: string;
  attachments?: ChatAttachment[];
}

export function openChatStream(config: ApiConfig, onEvent: (event: ChatEvent) => void): () => void {
  let stopped = false;
  let ctrl: AbortController | null = null;
  const base = config.apiUrl.replace(/\/graphql$/, '');

  const connect = async (): Promise<void> => {
    while (!stopped) {
      try {
        const token = await getAccessToken(config as HydraConfig);
        if (stopped) return;
        ctrl = new AbortController();
        const res = await fetch(`${base}/events/chat`, {
          headers: token ? { Authorization: `Bearer ${token}` } : {},
          signal: ctrl.signal,
        });
        if (!res.ok || !res.body) throw new Error(`stream ${res.status}`);
        const reader = res.body.getReader();
        const dec = new TextDecoder();
        let buf = '';
        while (!stopped) {
          const { done, value } = await reader.read();
          if (done) break;
          buf += dec.decode(value, { stream: true });
          const parts = buf.split('\n\n');
          buf = parts.pop() ?? '';
          for (const part of parts) {
            const line = part.split('\n').find((l) => l.startsWith('data: '));
            if (!line) continue;
            try {
              onEvent(JSON.parse(line.slice(6)) as ChatEvent);
            } catch {
              /* abaikan event rusak */
            }
          }
        }
      } catch {
        if (stopped) break;
      }
      if (!stopped) await new Promise((r) => setTimeout(r, 2500));
    }
  };
  void connect();
  return () => {
    stopped = true;
    ctrl?.abort();
  };
}
