import { t } from "../i18n";
import { authorizedFetch } from "./http";

/** Calls onChunk with every separator-terminated chunk, then with the rest. */
async function readChunks(
  response: Response,
  separator: string,
  onChunk: (chunk: string) => void,
) {
  if (!response.body) throw new Error(t("requestFailed"));
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  while (true) {
    const { value, done } = await reader.read();
    buffer += decoder.decode(value, { stream: !done });
    const chunks = buffer.split(separator);
    buffer = chunks.pop() ?? "";
    chunks.forEach(onChunk);
    if (done) break;
  }
  onChunk(buffer);
}

export async function streamNDJSON<T>(
  path: string,
  init: RequestInit,
  onEvent: (event: T) => void,
) {
  await readChunks(await authorizedFetch(path, init), "\n", (line) => {
    if (line.trim()) onEvent(JSON.parse(line) as T);
  });
}

function base64url(value: unknown) {
  let binary = "";
  for (const byte of new TextEncoder().encode(JSON.stringify(value)))
    binary += String.fromCharCode(byte);
  return btoa(binary)
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
}

const itemsPerRequest = 100;

/** Streams the availability of any number of items, one request at a time. */
export async function streamAvailability<T>(
  items: unknown[],
  onItem: (item: T) => void,
  signal?: AbortSignal,
) {
  for (let start = 0; start < items.length; start += itemsPerRequest) {
    const encoded = base64url(items.slice(start, start + itemsPerRequest));
    const response = await authorizedFetch(
      `/availability/stream?items=${encoded}`,
      { signal },
    );
    await readChunks(response, "\n\n", (event) => {
      const data = event.split("\n").find((line) => line.startsWith("data: "));
      if (data) onItem(JSON.parse(data.slice(6)) as T);
    });
  }
}
