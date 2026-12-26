import { ref, type InjectionKey } from "vue";
import type { RouteLocationNormalizedLoaded, Router } from "vue-router";
import { listIdFromPath } from "../shared/routes";
import type { Toast } from "../shared/toast";
import type { ListsStore } from "./listsStore";
import type { MediaList } from "./mediaLists";

type ListEdit =
  | { mode: "create"; name: string }
  | { mode: "rename" | "delete"; name: string; list: MediaList };

export function createListEditor(options: {
  router: Router;
  route: RouteLocationNormalizedLoaded;
  lists: ListsStore;
  toast: Toast;
}) {
  const { router, route, lists, toast } = options;
  const edit = ref<ListEdit | null>(null);

  function create() {
    edit.value = { mode: "create", name: "" };
  }

  function change(mode: "rename" | "delete", list: MediaList) {
    edit.value = { mode, list, name: list.name };
  }

  function close() {
    edit.value = null;
  }

  async function save() {
    const current = edit.value;
    if (!current) return;
    const name = current.name.trim();
    if (current.mode === "create") await lists.create(name);
    else if (current.mode === "rename")
      await lists.rename(current.list.id, name);
    else {
      await lists.remove(current.list.id);
      if (listIdFromPath(route.path) === current.list.id)
        await router.push("/lists");
    }
    close();
  }

  return { change, close, create, edit, save: toast.guard(save) };
}

export type ListEditor = ReturnType<typeof createListEditor>;
export const listEditorKey: InjectionKey<ListEditor> = Symbol("list editor");
