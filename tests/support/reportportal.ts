import type { ReporterDescription } from '@playwright/test';

function parseAttributes(raw: string | undefined): Array<{ key?: string; value: string }> {
  const attrs: Array<{ key?: string; value: string }> = [];
  if (!raw) return attrs;
  for (const part of raw.split(';')) {
    const value = part.trim();
    if (!value) continue;
    const idx = value.indexOf(':');
    attrs.push(idx > 0 ? { key: value.slice(0, idx), value: value.slice(idx + 1) } : { value });
  }
  return attrs;
}

/**
 * Build ReportPortal reporter config from RP_* env vars.
 * Returns null when reporting is not configured so local runs stay unchanged.
 */
export function playwrightReportPortalReporter(
  layer = 'e2e',
  service = 'edulink',
): ReporterDescription | null {
  const endpoint = (process.env.RP_ENDPOINT ?? '').replace(/\/$/, '');
  const apiKey = process.env.RP_API_KEY ?? '';
  const project = process.env.RP_PROJECT ?? '';
  if (!endpoint || !apiKey || !project) return null;

  return [
    '@reportportal/agent-js-playwright',
    {
      apiKey,
      endpoint: `${endpoint}/api/v2`,
      project,
      launch: process.env.RP_LAUNCH || `edulink-${layer}`,
      description: process.env.RP_DESCRIPTION || `EduLink Playwright ${layer} tests`,
      attributes: [
        { key: 'service', value: service },
        { key: 'layer', value: layer },
        { key: 'agent', value: 'playwright' },
        ...parseAttributes(process.env.RP_ATTRIBUTES),
      ],
      skippedIssue: true,
      uploadVideo: false,
      uploadTrace: false,
    },
  ];
}
