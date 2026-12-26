import { session } from "../shared/api/session";
import { t, type TranslationKey } from "../shared/i18n";

export type CountryOption = {
  iso_3166_1: string;
  english_name: string;
  native_name?: string;
};
export type ProductionCountryOption = {
  id: string;
  kind: "country" | "region";
  value: string;
  countryCode?: string;
  countryCount: number;
};

// Ranked by TMDB discover/movie total_results on 2026-08-29. Regional options
// deliberately exclude these countries so selecting a country and a region never overlaps.
export const PRINCIPAL_PRODUCTION_COUNTRIES = [
  "US",
  "FR",
  "GB",
  "DE",
  "JP",
  "ES",
  "IN",
  "BR",
] as const;

const PRODUCTION_REGIONS = [
  {
    id: "easternEurope",
    codes:
      "AL BA BG BY CZ EE HR HU LT LV MD ME MK PL RO RS SI SK UA XK SU XC YU CS",
  },
  {
    id: "otherEurope",
    codes:
      "AD AT BE CH CY DK FI FO GI GR IE IM IS LI LU MC MT NL NO PT SE SJ SM VA",
  },
  { id: "eastAsia", codes: "CN HK KP KR MN MO TW" },
  {
    id: "southSoutheastAsia",
    codes: "AF BD BN BT ID KH LA LK MM MV MY NP PH PK SG TH TL VN",
  },
  {
    id: "middleEastCentralAsia",
    codes:
      "AE AM AZ BH GE IL IQ IR JO KG KW KZ LB OM PS QA SA SY TJ TM TR UZ YE",
  },
  {
    id: "latinAmericaCaribbean",
    codes:
      "AG AI AN AR AW BB BO BQ BS BZ CL CO CR CU CW DM DO EC FK GD GF GP GT GY HN HT JM KN KY LC MQ MS NI PA PE PR PY SR SV SX TC TT UY VC VE VG VI",
  },
] as const;

export function productionCountryOptions(
  countries: CountryOption[],
): ProductionCountryOption[] {
  const available = new Map(
    countries
      .filter((country) => /^[A-Z]{2}$/.test(country.iso_3166_1))
      .map((country) => [country.iso_3166_1, country]),
  );
  const assigned = new Set<string>();
  const options: ProductionCountryOption[] = [];
  for (const code of PRINCIPAL_PRODUCTION_COUNTRIES) {
    if (!available.has(code)) continue;
    assigned.add(code);
    options.push({
      id: `country:${code}`,
      kind: "country",
      value: code,
      countryCode: code,
      countryCount: 1,
    });
  }
  for (const region of PRODUCTION_REGIONS) {
    const codes = region.codes
      .split(" ")
      .filter((code) => available.has(code) && !assigned.has(code));
    codes.forEach((code) => assigned.add(code));
    if (codes.length)
      options.push({
        id: `region:${region.id}`,
        kind: "region",
        value: codes.join("|"),
        countryCount: codes.length,
      });
  }
  const remaining = [...available.keys()]
    .filter((code) => !assigned.has(code))
    .sort();
  if (remaining.length)
    options.push({
      id: "region:otherRegions",
      kind: "region",
      value: remaining.join("|"),
      countryCount: remaining.length,
    });
  return options;
}

export function productionCountryLabel(option: ProductionCountryOption) {
  if (!option.countryCode)
    return t(option.id.slice("region:".length) as TranslationKey);
  const names = new Intl.DisplayNames([session.user?.language || "en-US"], {
    type: "region",
  });
  return names.of(option.countryCode) || option.countryCode;
}
