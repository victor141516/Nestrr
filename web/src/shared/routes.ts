export const isDetailPath = (path: string) =>
  /^\/(movie|tv|collection)\/\d+$/.test(path);

/** The list shown at a /lists/:id path, or 0 anywhere else. */
export const listIdFromPath = (path: string) =>
  Number(path.match(/^\/lists\/(\d+)$/)?.[1] || 0);
