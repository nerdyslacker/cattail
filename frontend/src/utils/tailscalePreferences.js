const keys = [
    'hostname',
    'shields_up',
    'stateful_filtering',
    'netfilter_mode',
    'posture_checking',
    'run_web_client',
]

export const changedTailscalePreferences = (current, draft) => Object.fromEntries(
    keys.filter(key => current[key] !== draft[key]).map(key => [key, draft[key]])
)
