async function readDownloadError(resp: Response, fallbackPrefix: string): Promise<Error> {
  let msg = `${fallbackPrefix} (${resp.status})`
  try {
    const data = (await resp.json()) as { error?: string }
    if (data?.error) msg = data.error
  } catch {
    // Ответ не JSON — оставляем текст со статусом.
  }
  return new Error(msg)
}

export function parseContentDispositionFilename(header: string, fallbackFilename: string): string {
  if (!header) return fallbackFilename
  const utf8Match = header.match(/filename\*\s*=\s*(?:UTF-8''|utf-8'')([^;\s]+)/i)
  if (utf8Match?.[1]) {
    try {
      const decoded = decodeURIComponent(utf8Match[1])
      if (decoded) return decoded
    } catch {
      // Некорректная percent-кодировка — пробуем обычное поле filename.
    }
  }
  const plainMatch = header.match(/filename\s*=\s*"([^"]+)"|filename\s*=\s*([^;\s]+)/i)
  const plain = plainMatch?.[1] || plainMatch?.[2]
  return plain || fallbackFilename
}

export async function downloadFile(url: string, fallbackFilename: string): Promise<void> {
  const resp = await fetch(url, { credentials: 'include' })
  if (!resp.ok) {
    throw await readDownloadError(resp, 'Ошибка экспорта')
  }
  await saveResponseBlob(resp, fallbackFilename)
}

export async function downloadPostedFile(url: string, body: FormData, fallbackFilename: string): Promise<void> {
  const resp = await fetch(url, { method: 'POST', credentials: 'include', body })
  if (!resp.ok) {
    throw await readDownloadError(resp, 'Ошибка заполнения')
  }
  await saveResponseBlob(resp, fallbackFilename)
}

async function saveResponseBlob(resp: Response, fallbackFilename: string): Promise<void> {
  const blob = await resp.blob()
  const disp = resp.headers.get('content-disposition') || ''
  const filename = parseContentDispositionFilename(disp, fallbackFilename)

  const objectUrl = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = objectUrl
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(objectUrl)
}

export function openPrintTab(url: string): void {
  window.open(url, '_blank', 'noopener,noreferrer')
}
