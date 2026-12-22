export interface AttendanceOfflineQueueStrings {
  allSynced: string;
  nothingToQueue: string;
  offlineLabel: string;
  offlineSafe: string;
  queuedWord: string;
  savedOffline: string;
  saveOfflineCopy: string;
  stillQueuedSuffix: string;
  syncing: string;
  syncsWhenOnline: string;
  willSync: string;
}

export interface AttendanceOfflineQueueProps {
  sessionId: string;
  schoolId: string;
  formId?: string;
  /** Endpoint sync antrean (default app client). */
  syncUrl?: string;
  /** Kunci localStorage antrean. */
  storageKey?: string;
  /** Label UI dari pemanggil (kamus i18n app). */
  strings: AttendanceOfflineQueueStrings;
}
