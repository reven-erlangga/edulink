// Custom node:test reporter that sends a launch to ReportPortal using the
// official @reportportal/client-javascript library. Inactive without RP_* env.
import path from 'node:path';
import RPClient from '@reportportal/client-javascript';
import { STATUSES, TEST_ITEM_TYPES } from '@reportportal/client-javascript/constants';

function parseAttributes(raw, defaults) {
  const attrs = [...defaults];
  if (!raw) return attrs;
  for (const part of raw.split(';')) {
    const value = part.trim();
    if (!value) continue;
    const idx = value.indexOf(':');
    attrs.push(idx > 0 ? { key: value.slice(0, idx), value: value.slice(idx + 1) } : { value });
  }
  return attrs;
}

function errorMessage(error) {
  if (!error) return '';
  if (typeof error === 'string') return error;
  if (typeof error.message === 'string') return error.message;
  try {
    return JSON.stringify(error);
  } catch {
    return String(error);
  }
}

export default async function* reportPortalReporter(source) {
  const endpoint = (process.env.RP_ENDPOINT ?? '').replace(/\/$/, '');
  const apiKey = process.env.RP_API_KEY ?? '';
  const project = process.env.RP_PROJECT ?? '';
  const enabled = Boolean(endpoint && apiKey && project);
  const reporterStart = Date.now();
  const events = [];
  for await (const event of source) {
    events.push(event);
  }
  if (!enabled) return;

  const launchName = process.env.RP_LAUNCH || 'edulink-node-tests';
  const service = process.env.RP_SERVICE || 'frontend';
  const layer = process.env.RP_LAYER || 'unit';
  const attributes = parseAttributes(process.env.RP_ATTRIBUTES, [
    { key: 'service', value: service },
    { key: 'layer', value: layer },
    { key: 'agent', value: 'node-test-reporter' },
  ]);

  const items = new Map();
  const order = [];
  const children = new Set();

  for (const event of events) {
    const data = event?.data ?? {};
    if (event.type === 'test:start' && data.testId != null) {
      if (!items.has(data.testId)) {
        items.set(data.testId, {
          id: data.testId,
          parentId: data.parentId ?? 0,
          name: data.name ?? 'test',
          file: data.file ?? data.entryFile ?? '',
          startTime: reporterStart,
          status: STATUSES.PASSED,
          finished: false,
          error: '',
          isSuite: false,
        });
        order.push(data.testId);
      }
      if (data.parentId) children.add(data.parentId);
    } else if ((event.type === 'test:pass' || event.type === 'test:fail') && data.testId != null) {
      let item = items.get(data.testId);
      if (!item) {
        item = {
          id: data.testId,
          parentId: data.parentId ?? 0,
          name: data.name ?? 'test',
          file: data.file ?? data.entryFile ?? '',
          startTime: reporterStart,
          status: STATUSES.PASSED,
          finished: false,
          error: '',
          isSuite: false,
        };
        items.set(data.testId, item);
        order.push(data.testId);
      }
      if (data.parentId) children.add(data.parentId);
      if (event.type === 'test:fail') {
        item.status = STATUSES.FAILED;
        item.error = errorMessage(data.details?.error);
      } else if (data.skip || data.todo) {
        item.status = STATUSES.SKIPPED;
      } else {
        item.status = STATUSES.PASSED;
      }
      item.finished = true;
      if (data.details?.type === 'suite') item.isSuite = true;
      item.durationMs = Number(data.details?.duration_ms ?? 0);
    }
  }

  if (items.size === 0) return;

  // ReportPortal aggregates launch statistics from suite/test children. Wrap
  // top-level node:test items in a per-file SUITE and report leaf tests as STEP.
  const fileSuites = new Map();
  for (const id of order) {
    const item = items.get(id);
    let parentId = item.parentId;
    if (!parentId || !items.has(parentId)) {
      const fileName = item.file || process.cwd();
      let suiteId = fileSuites.get(fileName);
      if (!suiteId) {
        suiteId = `suite:${fileName}`;
        const rel = path.relative(process.cwd(), fileName) || path.basename(fileName);
        const suiteItem = {
          id: suiteId,
          parentId: 0,
          name: rel,
          file: fileName,
          startTime: reporterStart,
          status: STATUSES.PASSED,
          finished: true,
          error: '',
          isSuite: true,
          durationMs: 0,
        };
        items.set(suiteId, suiteItem);
        order.unshift(suiteId);
        fileSuites.set(fileName, suiteId);
      }
      item.parentId = suiteId;
    }
  }
  // Propagate failures to parent suites (including synthetic file suites).
  for (const id of [...order].reverse()) {
    const item = items.get(id);
    if (item.parentId && item.status === STATUSES.FAILED) {
      const parent = items.get(item.parentId);
      if (parent) parent.status = STATUSES.FAILED;
    }
  }

  try {
    const client = new RPClient({
      apiKey,
      endpoint: `${endpoint}/api/v1`,
      launch: launchName,
      project,
      skippedIsNotIssue: true,
    });
    const launch = client.startLaunch({
      name: launchName,
      startTime: reporterStart,
      attributes,
      description: `node:test ${layer} results`,
    });
    await launch.promise;

    const tempIds = new Map();
    const starts = [];
    for (const id of order) {
      const item = items.get(id);
      const parentTempId = item.parentId ? tempIds.get(item.parentId) : undefined;
      const type = children.has(id) || item.isSuite ? TEST_ITEM_TYPES.SUITE : TEST_ITEM_TYPES.STEP;
      const started = client.startTestItem(
        {
          name: item.name,
          type,
          startTime: item.startTime,
          codeRef: item.file || undefined,
          description: item.error ? errorMessage(item.error) : undefined,
        },
        launch.tempId,
        parentTempId,
      );
      tempIds.set(id, started.tempId);
      starts.push(started.promise.catch(() => undefined));
    }
    await Promise.allSettled(starts);

    const finishes = [];
    const reversed = [...order].reverse();
    let anyFailed = false;
    for (const id of reversed) {
      const item = items.get(id);
      const tempId = tempIds.get(id);
      if (!tempId) continue;
      if (item.status === STATUSES.FAILED) anyFailed = true;
      const endTime = Date.now();
      const finished = client.finishTestItem(tempId, {
        endTime,
        status: item.status,
        description: item.error ? errorMessage(item.error) : undefined,
      });
      finishes.push(finished.promise.catch(() => undefined));
    }
    await Promise.allSettled(finishes);

    const finish = client.finishLaunch(launch.tempId, {
      endTime: Date.now(),
      status: anyFailed ? STATUSES.FAILED : STATUSES.PASSED,
    });
    await finish.promise;
  } catch (error) {
    console.error('[reportportal] warning: failed to upload node test results:', errorMessage(error));
  }
}
