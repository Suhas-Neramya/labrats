export type HCaptcha = {
  render: (element: HTMLElement, options: { sitekey: string; callback: (token: string) => void; 'error-callback': (error: string) => void; 'expired-callback': () => void }) => string;
  reset: (widget: string) => void;
  remove: (widget: string) => void;
};

declare global {
  interface Window { hcaptcha?: HCaptcha; govaiHCaptchaReady?: () => void }
}

let pending: Promise<HCaptcha> | undefined;

export function loadHCaptcha(): Promise<HCaptcha> {
  if (window.hcaptcha) return Promise.resolve(window.hcaptcha);
  if (pending) return pending;
  pending = new Promise((resolve, reject) => {
    const script = document.createElement('script');
    const timeout = setTimeout(() => fail(), 20_000);
    const fail = () => {
      clearTimeout(timeout); script.remove(); pending = undefined;
      reject(new Error('Verification could not load. Check your connection or content blocker and retry.'));
    };
    window.govaiHCaptchaReady = () => {
      clearTimeout(timeout);
      if (window.hcaptcha) resolve(window.hcaptcha);
      else fail();
    };
    script.src = 'https://js.hcaptcha.com/1/api.js?onload=govaiHCaptchaReady&render=explicit';
    script.async = true;
    script.onerror = fail;
    document.head.append(script);
  });
  return pending;
}
