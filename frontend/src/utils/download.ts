// Triggers a browser file download from in-memory content, with no backend
// involvement — used for data that only ever lives in the client (e.g. an
// ad-hoc network scan result that was never persisted anywhere).
export function downloadBlob(filename: string, content: string, mime: string) {
  const blob = new Blob([content], { type: mime })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}
