import type { VerificationImage } from '../api/types.ts';

export function scalePoint(clientX: number, clientY: number, rect: Pick<DOMRect, 'left' | 'top' | 'width' | 'height'>, image: Pick<VerificationImage, 'width' | 'height'>) {
  return {
    x: Math.max(0, Math.min(image.width - 1, Math.round((clientX - rect.left) * image.width / rect.width))),
    y: Math.max(0, Math.min(image.height - 1, Math.round((clientY - rect.top) * image.height / rect.height))),
  };
}
