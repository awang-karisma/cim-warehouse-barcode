import { createEffect, createSignal, onCleanup, Show } from 'solid-js';
import { IconX } from '@tabler/icons-solidjs';
import { Button } from '~/components/ui/button';

export interface CameraScanDialogProps {
  open: boolean;
  onClose: () => void;
  onDetected: (code: string) => void;
}

export function CameraScanDialog(props: CameraScanDialogProps) {
  const [error, setError] = createSignal('');
  let videoEl: HTMLVideoElement | undefined;
  let stream: MediaStream | undefined;
  let rafId = 0;
  let lastCode = '';
  let lastTime = 0;

  const stopCamera = () => {
    if (rafId) cancelAnimationFrame(rafId);
    rafId = 0;
    stream?.getTracks().forEach((t) => t.stop());
    stream = undefined;
  };

  createEffect(() => {
    if (!props.open) {
      stopCamera();
      return;
    }
    setError('');
    const Detector = (window as unknown as { BarcodeDetector?: new (opts?: { formats: string[] }) => { detect: (src: HTMLVideoElement) => Promise<Array<{ rawValue?: string }>> } }).BarcodeDetector;
    if (!Detector) {
      setError('Camera barcode detection is not supported in this browser. Use a handheld HID scanner or Chrome/Android.');
      return;
    }

    let cancelled = false;
    void (async () => {
      try {
        stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' } });
        if (cancelled) {
          stopCamera();
          return;
        }
        if (videoEl) {
          videoEl.srcObject = stream;
          await videoEl.play();
        }
        const detector = new Detector({
          formats: ['ean_13', 'ean_8', 'upc_a', 'code_128', 'code_39', 'qr_code', 'data_matrix'],
        });
        const tick = async () => {
          if (cancelled || !videoEl || videoEl.readyState < 2) {
            if (!cancelled) rafId = requestAnimationFrame(tick);
            return;
          }
          try {
            const codes = await detector.detect(videoEl);
            const raw = codes[0]?.rawValue?.trim();
            if (raw) {
              const now = Date.now();
              if (raw !== lastCode || now - lastTime > 1200) {
                lastCode = raw;
                lastTime = now;
                props.onDetected(raw);
              }
            }
          } catch {
            // ignore transient frame decode errors
          }
          if (!cancelled) rafId = requestAnimationFrame(tick);
        };
        rafId = requestAnimationFrame(tick);
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Unable to access camera');
      }
    })();

    onCleanup(() => {
      cancelled = true;
      stopCamera();
    });
  });

  return (
    <Show when={props.open}>
      <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
        <div class="w-full max-w-md rounded-lg border bg-card p-4 shadow-lg space-y-3">
          <div class="flex items-center justify-between">
            <h3 class="text-sm font-semibold">Camera Barcode Scanner</h3>
            <Button type="button" variant="ghost" size="icon" onClick={props.onClose}>
              <IconX class="size-4" />
            </Button>
          </div>
          <Show when={error()} fallback={<video ref={videoEl} class="w-full rounded-md bg-black aspect-video object-cover" muted playsinline />}>
            {(msg) => <p class="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs text-destructive">{msg()}</p>}
          </Show>
          <div class="flex justify-end">
            <Button type="button" variant="outline" size="sm" onClick={props.onClose}>
              Close
            </Button>
          </div>
        </div>
      </div>
    </Show>
  );
}
