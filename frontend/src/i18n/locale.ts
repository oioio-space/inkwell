/** The interface's languages, and the one in force (I18N1-b replaces the choice with Go's negotiation). */
export type Locale = "fr" | "en";

/** The UI language: French by default, English when the system asks for it. */
export const lang: Locale = navigator.language.toLowerCase().startsWith("en") ? "en" : "fr";
