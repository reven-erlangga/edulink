/**
 * Portal ke <body>: elemen fixed (sheet dialog, bottom nav) dipindah keluar
 * root Framework7 agar tidak terjebak stacking context halaman — z-index
 * berapa pun kalah oleh bottom navigation yang sudah di <body> (6000)
 * bila sheet masih di dalam halaman F7. Pola sama dengan MobileTabBar.
 */
export function portalToBody(node: HTMLElement) {
  if (typeof document !== 'undefined' && node.parentElement !== document.body) {
    document.body.appendChild(node);
  }
  return {
    destroy() {
      node.remove();
    },
  };
}
