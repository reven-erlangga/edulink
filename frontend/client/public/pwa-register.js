/* Registrasi service worker + prompt update (plans/30 §6).
   Dimuat sebagai script biasa dari shell; tidak bergantung framework. */
(function () {
  if (!('serviceWorker' in navigator)) return;

  var reloading = false;
  navigator.serviceWorker.addEventListener('controllerchange', function () {
    if (reloading) return;
    reloading = true;
    window.location.reload();
  });

  function showUpdateBanner(waitingWorker) {
    if (document.getElementById('edulink-sw-update')) return;
    var bar = document.createElement('div');
    bar.id = 'edulink-sw-update';
    bar.setAttribute(
      'style',
      'position:fixed;left:12px;right:12px;bottom:calc(12px + env(safe-area-inset-bottom));z-index:9999;' +
        'display:flex;align-items:center;gap:10px;padding:10px 12px;border-radius:12px;' +
        'background:#18181b;color:#fafafa;font:14px system-ui,sans-serif;box-shadow:0 10px 30px rgba(0,0,0,.35)'
    );
    var label = document.createElement('span');
    label.textContent = 'Versi baru tersedia.';
    label.style.flex = '1';
    var reloadBtn = document.createElement('button');
    reloadBtn.type = 'button';
    reloadBtn.textContent = 'Muat ulang';
    reloadBtn.setAttribute(
      'style',
      'background:#2456d6;color:#fff;border:0;border-radius:8px;padding:8px 14px;font-weight:600;cursor:pointer'
    );
    reloadBtn.addEventListener('click', function () {
      if (waitingWorker) waitingWorker.postMessage({ type: 'SKIP_WAITING' });
      bar.remove();
    });
    var dismissBtn = document.createElement('button');
    dismissBtn.type = 'button';
    dismissBtn.textContent = 'Nanti';
    dismissBtn.setAttribute(
      'style',
      'background:transparent;color:#d4d4d8;border:0;border-radius:8px;padding:8px 10px;cursor:pointer'
    );
    dismissBtn.addEventListener('click', function () {
      bar.remove();
    });
    bar.appendChild(label);
    bar.appendChild(reloadBtn);
    bar.appendChild(dismissBtn);
    document.body.appendChild(bar);
  }

  navigator.serviceWorker
    .register('/sw.js')
    .then(function (registration) {
      if (registration.waiting && navigator.serviceWorker.controller) {
        showUpdateBanner(registration.waiting);
      }
      registration.addEventListener('updatefound', function () {
        var installing = registration.installing;
        if (!installing) return;
        installing.addEventListener('statechange', function () {
          if (installing.state === 'installed' && navigator.serviceWorker.controller) {
            showUpdateBanner(installing);
          }
        });
      });
    })
    .catch(function () {
      /* SW gagal daftar tidak boleh mengganggu aplikasi */
    });
})();
