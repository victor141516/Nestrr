export function artwork(path?: string | null, size = "w500") {
  if (!path) return "";
  // The URL is stable: the backend stores and serves this exact immutable size.
  return `/api/v1/images/cache?path=${encodeURIComponent(path)}&size=${size}`;
}
