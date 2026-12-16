export function initialPreference(key, fallback, legacyKey) {
  for (const candidate of [`portbeacon:${key}`, legacyKey && `portiye:${legacyKey}`]) {
    if (!candidate) continue;
    try {
      const raw = localStorage.getItem(candidate);
      if (raw === null) continue;
      const value = JSON.parse(raw);
      if (Array.isArray(fallback) ? Array.isArray(value) && value.every(item => typeof item === "string") : typeof value === typeof fallback) {
        return value;
      }
    } catch {
      // Try the legacy key or default if WebView storage is unavailable.
    }
  }
  return fallback;
}

export function writePreference(key, value) {
  try {
    localStorage.setItem(`portbeacon:${key}`, JSON.stringify(value));
  } catch {
    // The current view continues to work if its settings cannot be saved.
  }
}
