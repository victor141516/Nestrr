import type { LocationQueryValue } from "vue-router";

export type RouteQueryValue =
  LocationQueryValue | LocationQueryValue[] | undefined;
export type RouteQuery = Record<string, RouteQueryValue>;

export function queryString(value: RouteQueryValue): string {
  if (Array.isArray(value)) return value[0] || "";
  return value || "";
}
