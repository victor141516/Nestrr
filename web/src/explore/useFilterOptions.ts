import { ref, shallowRef } from "vue";
import type { CatalogMediaType } from "../media/mediaType";
import { api } from "../shared/api/http";
import type { FilterOption } from "./movieFilters";
import type { CountryOption } from "./productionCountries";

const countryLabel = (country: CountryOption) =>
  country.native_name || country.english_name;

/** The genres and countries offered for one media type in one language. */
export function useFilterOptions() {
  const genres = ref<FilterOption[]>([]);
  const countries = ref<CountryOption[]>([]);
  const loading = shallowRef(false);
  let countriesLanguage = "";
  let current: { key: string; loaded: Promise<void> } | null = null;

  async function load(kind: CatalogMediaType, language: string, key: string) {
    const isCurrent = () => current?.key === key;
    loading.value = true;
    try {
      const [genreDocument, countryList] = await Promise.all([
        api<{ genres?: FilterOption[] }>(
          `/catalog/genre/${kind}/list?language=${language}`,
        ),
        countriesLanguage === language
          ? null
          : api<CountryOption[]>(
              `/catalog/configuration/countries?language=${language}`,
            ),
      ]);
      if (!isCurrent()) return;
      genres.value = genreDocument.genres || [];
      if (countryList) {
        countries.value = countryList.sort((a, b) =>
          countryLabel(a).localeCompare(countryLabel(b)),
        );
        countriesLanguage = language;
      }
    } catch (reason) {
      if (!isCurrent()) return;
      current = null;
      throw reason;
    } finally {
      if (!current || isCurrent()) loading.value = false;
    }
  }

  /** Resolves once the options are loaded; a failure is not remembered. */
  function ensure(kind: CatalogMediaType, language: string) {
    const key = `${kind}:${language}`;
    if (current?.key !== key) {
      current = { key, loaded: Promise.resolve() };
      current.loaded = load(kind, language, key);
    }
    return current.loaded;
  }

  return { countries, ensure, genres, loading };
}
