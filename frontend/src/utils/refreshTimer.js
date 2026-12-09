export function replaceRefreshTimer(timer, refresh, seconds) {
  if (timer != null) clearInterval(timer)
  return setInterval(refresh, seconds * 1000)
}
