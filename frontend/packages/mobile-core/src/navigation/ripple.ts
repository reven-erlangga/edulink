/**
 * Efek ripple material untuk kartu/menu navigasi (delegasi event).
 * Koordinat dihitung relatif terhadap padding-box host (dikurangi border)
 * agar pusat ripple persis di titik sentuh; hanya satu ink per host.
 */
export function ripple(node: HTMLElement, selector = 'a, button') {
  function onPointerDown(event: PointerEvent): void {
    const target = event.target as HTMLElement | null;
    const host = target?.closest<HTMLElement>(selector);
    if (!host || !node.contains(host)) return;
    const rect = host.getBoundingClientRect();
    if (!rect.width || !rect.height) return;
    const cs = getComputedStyle(host);
    const borderLeft = parseFloat(cs.borderLeftWidth) || 0;
    const borderTop = parseFloat(cs.borderTopWidth) || 0;
    if (cs.position === 'static') host.style.position = 'relative';
    if (cs.overflow === 'visible') host.style.overflow = 'hidden';
    host.querySelectorAll(':scope > .ripple-ink').forEach((old) => old.remove());
    const size = Math.max(rect.width, rect.height) * 2.1;
    const ink = document.createElement('span');
    ink.className = 'ripple-ink';
    ink.style.width = `${size}px`;
    ink.style.height = `${size}px`;
    ink.style.left = `${event.clientX - rect.left - borderLeft - size / 2}px`;
    ink.style.top = `${event.clientY - rect.top - borderTop - size / 2}px`;
    host.appendChild(ink);
    ink.addEventListener('animationend', () => ink.remove(), { once: true });
    window.setTimeout(() => ink.remove(), 700);
  }

  node.addEventListener('pointerdown', onPointerDown);
  return {
    destroy() {
      node.removeEventListener('pointerdown', onPointerDown);
    },
  };
}
