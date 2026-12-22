export interface DiscussionThread {
  id: string;
  targetType: 'material' | 'assignment' | 'topic';
  targetTitle: string;
  courseName: string;
  questionTitle: string;
  askedBy: string;
  askedAt: string;
  messages: DiscussionMessage[];
}

export interface DiscussionMessage {
  id: string;
  authorId: string;
  authorName: string;
  role: 'teacher' | 'student';
  avatar?: string;
  createdAt: string;
  content: string;
  likes: number;
  isTeacherAnswer?: boolean;
}

export interface DiscussionForumStrings {
  askedByPrefix: string;
  badge: string;
  helpful: string;
  justNow: string;
  labelAssignment: string;
  labelMaterial: string;
  openTopics: string;
  referencePrefix: string;
  repliesSuffix: string;
  replyLabel: string;
  replyPlaceholderAs: string;
  sendReply: string;
  studentBadge: string;
  studentMode: string;
  subtitle: string;
  teacherBadge: string;
  teacherMode: string;
  title: string;
  verifiedAnswer: string;
  verifiedCheckbox: string;
}
