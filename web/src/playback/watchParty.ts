import { api } from "../shared/api/http";
import type { MediaInput } from "../media/media";

export type WatchPartyRoom = { roomId: string; playerUrl: string };

const storageKey = (roomId: string) => `nestrr:watch-party:${roomId}`;

export const createRoom = (input: MediaInput) =>
  api<WatchPartyRoom>("/playback/rooms", {
    method: "POST",
    body: JSON.stringify(input),
  });

/** Lets this tab reopen the room after a reload. */
export function rememberRoom(room: WatchPartyRoom) {
  try {
    sessionStorage.setItem(storageKey(room.roomId), room.playerUrl);
  } catch {
    // Playback can still proceed if browser storage is unavailable.
  }
}

/** The player URL of a room this tab has opened before. */
export function recallRoom(roomId: string): string | null {
  try {
    return sessionStorage.getItem(storageKey(roomId));
  } catch {
    return null;
  }
}
