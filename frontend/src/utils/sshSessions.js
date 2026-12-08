export const nextSSHSessionId = (sessions, closingId) => {
    const index = sessions.findIndex(session => session.id === closingId)
    if (index < 0) return null
    return sessions[index - 1]?.id ?? sessions[index + 1]?.id ?? null
}
