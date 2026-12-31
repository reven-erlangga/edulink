export type TimelineTone = 'neutral' | 'info' | 'success' | 'warning' | 'danger';

export interface TimelineItem {
  id: string;
  /** Primary line of the entry (e.g. reason text). */
  title: string;
  /** Optional supporting detail below the title. */
  description?: string | null;
  /** Display-ready timestamp label. */
  timestamp?: string | null;
  /** Machine-readable ISO timestamp for `<time datetime>`. */
  dateTime?: string | null;
  tone?: TimelineTone;
}

export interface TimelineProps {
  items: TimelineItem[];
  ariaLabel?: string;
  class?: string;
}
