import list from "../../internal/sites/sites.json";

export type Site = (typeof list)[number];
export const sites: Site[] = list;
export const siteName = (id: string) => sites.find((s) => s.id === id)?.name ?? id;
