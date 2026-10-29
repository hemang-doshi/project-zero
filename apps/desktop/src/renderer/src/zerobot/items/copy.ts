export function copyText(text: string): void {
  try {
    void navigator.clipboard?.writeText(text).catch(() => undefined)
  } catch {
    // Clipboard access can be denied; copying is a convenience only.
  }
}
