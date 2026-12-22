export interface LearningMaterial {
  id: string;
  courseId: string;
  sessionNumber: number;
  title: string;
  summaryText: string;
  referenceLinks: { title: string; url: string }[];
  attachments: { fileName: string; fileSize: string; fileType: 'pdf' | 'docx' | 'slide' }[];
  publishStatus: 'draft' | 'published' | 'scheduled';
  scheduledAt?: string;
  publishedAt?: string;
  authorName: string;
}

export interface MaterialManagerStrings {
  attachmentsTitle: string;
  by: string;
  cancel: string;
  discuss: string;
  downloadTitle: string;
  dropClick: string;
  dropDrag: string;
  dropHint: string;
  fieldAttachments: string;
  fieldMaterialTitle: string;
  fieldRef: string;
  fieldSummary: string;
  filterAll: string;
  filterDraft: string;
  filterPublished: string;
  filterScheduled: string;
  modalTitle: string;
  pubDraft: string;
  pubDraftHint: string;
  pubNow: string;
  pubNowHint: string;
  pubScheduled: string;
  pubScheduledHint: string;
  publishStatus: string;
  refTitlePh: string;
  refsTitle: string;
  releasedOn: string;
  saveMaterial: string;
  scheduledAtLabel: string;
  scheduledFallback: string;
  session: string;
  sessionLabel: string;
  statusDraft: string;
  statusPublished: string;
  statusScheduledPrefix: string;
  subtitle: string;
  summaryPh: string;
  summaryTitle: string;
  title: string;
  titlePh: string;
  todayJustNow: string;
  uploadNew: string;
}
