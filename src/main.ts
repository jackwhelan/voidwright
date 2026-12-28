import './styles.css';
import { VoidwrightApp } from './client-view/app';

const isNativeCapacitor = Boolean(
  (window as { Capacitor?: { isNativePlatform?: () => boolean } }).Capacitor?.isNativePlatform?.(),
);

// Register PWA service worker for standalone Add to Home Screen & offline launch (skip inside native Capacitor shell)
if (!isNativeCapacitor && 'serviceWorker' in navigator && import.meta.env.PROD) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('./sw.js').catch(() => {
      // Non-fatal if browser blocks SW in private/embedded contexts
    });
  });
}

new VoidwrightApp(42077);
