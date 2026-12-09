export const appendPingSample = (history, sample, limit = 60) => [...history, sample].slice(-limit)

export const createPeerPingLoop = ({
  ping,
  onResult,
  onError,
  interval = 1000,
  schedule = setTimeout,
  cancel = clearTimeout,
}) => {
  let running = false
  let timer = null
  let request = null
  let generation = 0

  const stop = () => {
    running = false
    generation++
    if (timer !== null) {
      cancel(timer)
      timer = null
    }
    request?.cancel?.()
    request = null
  }

  const tick = async token => {
    try {
      request = ping()
      const result = await request
      request = null
      if (!running || token !== generation) return
      onResult(result)
      if (!result.success) {
        stop()
        return
      }
      timer = schedule(() => tick(token), interval)
    } catch (error) {
      if (!running || token !== generation) return
      onError(error)
      stop()
    }
  }

  const start = () => {
    if (running) return
    running = true
    const token = ++generation
    void tick(token)
  }

  return {
    start,
    stop,
    isRunning: () => running,
  }
}
