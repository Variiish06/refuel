/**
 * Resize a photo in the browser to at most `max` px on the long side, as JPEG `quality`.
 * Browsers apply EXIF orientation when decoding (iOS 13.4+), so the result is upright.
 */
export async function resizeImage(file: File, max = 1600, quality = 0.8): Promise<Blob> {
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.decoding = 'async';
    img.src = url;
    await img.decode();
    const scale = Math.min(1, max / Math.max(img.naturalWidth, img.naturalHeight));
    const w = Math.round(img.naturalWidth * scale);
    const h = Math.round(img.naturalHeight * scale);
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d')!;
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(img, 0, 0, w, h);
    const blob = await new Promise<Blob | null>((res) => canvas.toBlob(res, 'image/jpeg', quality));
    canvas.width = canvas.height = 0; // free the bitmap early on iOS
    if (!blob) throw new Error('Couldn’t read that photo.');
    return blob;
  } finally {
    URL.revokeObjectURL(url);
  }
}
