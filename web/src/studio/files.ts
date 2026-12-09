export function download(data: BlobPart, filename: string, type = 'application/json') {
  const url = URL.createObjectURL(new Blob([data], { type }))
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  anchor.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

export function decodeBytes(data: string) {
  return Uint8Array.from(atob(data), (character) => character.charCodeAt(0))
}

export async function fileBase64(file: Blob) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result).split(',')[1] ?? '')
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

export function errorText(error: unknown) {
  return error instanceof Error ? error.message : String(error)
}
