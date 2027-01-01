import { t } from './i18n.ts'

const longestSide = 1280

/** The largest square in the middle of a picture. */
export function squareOf(width: number, height: number) {
  const side = Math.min(width, height)
  return { x: Math.floor((width - side) / 2), y: Math.floor((height - side) / 2), side }
}

const portraitSide = 256

/** Cuts a photo to the square a profile picture is, small enough to be sent along with every page. */
export async function portrait(file: File): Promise<Blob> {
  let bitmap: ImageBitmap
  try {
    bitmap = await createImageBitmap(file)
  } catch {
    throw new Error(t.errors.photoFormat)
  }
  const { x, y, side } = squareOf(bitmap.width, bitmap.height)
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = Math.min(portraitSide, side)
  const context = canvas.getContext('2d')!
  context.fillStyle = '#fff' // a JPEG has no transparency, and what was transparent would turn black
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.drawImage(bitmap, x, y, side, side, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error(t.errors.photoFailed))), 'image/jpeg', 0.85),
  )
}

/** A barcode needs more of the picture than a plate does: its narrowest bars must stay a few pixels wide. */
export const barcodeSide = 2000

/**
 * Shrinks a photo before the upload. Drawing it anew also drops place and camera data;
 * the server does the same again and does not rely on this.
 */
export async function shrink(file: File, longest = longestSide): Promise<Blob> {
  let bitmap: ImageBitmap
  try {
    bitmap = await createImageBitmap(file)
  } catch {
    throw new Error(t.errors.photoFormat)
  }
  const factor = Math.min(1, longest / Math.max(bitmap.width, bitmap.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.round(bitmap.width * factor)
  canvas.height = Math.round(bitmap.height * factor)
  canvas.getContext('2d')!.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error(t.errors.photoFailed))), 'image/jpeg', 0.85),
  )
}
