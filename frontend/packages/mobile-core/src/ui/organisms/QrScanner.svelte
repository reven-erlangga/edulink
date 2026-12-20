<!-- ORGANISM · QrScanner — kamera + decode QR (getUserMedia + jsqr), tanpa API native. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import jsQR from 'jsqr';

  interface Props {
    active?: boolean;
    ariaLabel?: string;
    onDetected: (token: string) => void;
    onError?: (code: 'CAMERA_DENIED' | 'CAMERA_UNAVAILABLE' | 'CAMERA_FAILED') => void;
  }

  let { active = true, ariaLabel = 'Pindai QR', onDetected, onError = undefined }: Props = $props();

  let videoEl = $state<HTMLVideoElement>();
  let canvasEl = $state<HTMLCanvasElement>();
  let mounted = $state(false);
  let stream: MediaStream | null = null;
  let raf = 0;
  let stopped = true;
  let starting = false;
  let lastCode = '';

  function stop(): void {
    stopped = true;
    if (raf) cancelAnimationFrame(raf);
    raf = 0;
    if (stream) {
      for (const track of stream.getTracks()) track.stop();
      stream = null;
    }
    if (videoEl) videoEl.srcObject = null;
  }

  async function start(): Promise<void> {
    if (starting || stream) return;
    starting = true;
    stopped = false;
    lastCode = '';
    if (typeof navigator === 'undefined' || !navigator.mediaDevices?.getUserMedia) {
      starting = false;
      stopped = true;
      onError?.('CAMERA_UNAVAILABLE');
      return;
    }
    try {
      const s = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: { ideal: 'environment' } },
        audio: false,
      });
      if (stopped) {
        for (const track of s.getTracks()) track.stop();
        starting = false;
        return;
      }
      stream = s;
      if (videoEl) {
        videoEl.srcObject = s;
        await videoEl.play().catch(() => {});
      }
      starting = false;
      scan();
    } catch (e) {
      starting = false;
      stopped = true;
      const name = e instanceof Error ? e.name : '';
      if (name === 'NotAllowedError' || name === 'SecurityError') onError?.('CAMERA_DENIED');
      else if (name === 'NotFoundError' || name === 'OverconstrainedError') onError?.('CAMERA_UNAVAILABLE');
      else onError?.('CAMERA_FAILED');
    }
  }

  function scan(): void {
    if (stopped || !videoEl || !canvasEl) return;
    if (videoEl.readyState >= 2 && videoEl.videoWidth > 0 && videoEl.videoHeight > 0) {
      const w = videoEl.videoWidth;
      const h = videoEl.videoHeight;
      canvasEl.width = w;
      canvasEl.height = h;
      const ctx = canvasEl.getContext('2d', { willReadFrequently: true });
      if (ctx) {
        ctx.drawImage(videoEl, 0, 0, w, h);
        const image = ctx.getImageData(0, 0, w, h);
        const code = jsQR(image.data, w, h, { inversionAttempts: 'dontInvert' });
        if (code?.data && code.data !== lastCode) {
          lastCode = code.data;
          stop();
          onDetected(code.data);
          return;
        }
      }
    }
    raf = requestAnimationFrame(scan);
  }

  $effect(() => {
    if (!mounted) return;
    if (!active) {
      stop();
      return;
    }
    stopped = false;
    void start();
    return () => stop();
  });

  onMount(() => {
    mounted = true;
    return () => {
      mounted = false;
      stop();
    };
  });
</script>

<div class="qr-scanner">
  <video bind:this={videoEl} class="qr-video" playsinline muted aria-label={ariaLabel}></video>
  <canvas bind:this={canvasEl} hidden aria-hidden="true"></canvas>
  <span class="qr-frame" aria-hidden="true"></span>
</div>
