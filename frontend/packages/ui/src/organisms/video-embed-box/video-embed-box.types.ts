export interface VideoEmbedBoxStrings {
  title: string;
  hint: string;
  copied: string;
  copy: string;
  openEmbed: string;
  watchLink: string;
}

export interface VideoEmbedBoxProps {
  embedUrl: string;
  embedCode: string;
  watchUrl: string;
  /** Label UI dari pemanggil (kamus i18n app) — komponen tidak tahu sumber bahasa. */
  strings: VideoEmbedBoxStrings;
}
