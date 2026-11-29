// Writes src/i18n/messages.d.ts from src/i18n/fr.json (I18N1-a rule I-4): `node scripts/i18n-types.mjs`, from frontend/.
import { readFileSync, writeFileSync } from "node:fs";
import { messageTypes } from "../src/build/mf2Types.ts";

const source = JSON.parse(readFileSync(new URL("../src/i18n/fr.json", import.meta.url), "utf8"));
writeFileSync(new URL("../src/i18n/messages.d.ts", import.meta.url), messageTypes(source));
