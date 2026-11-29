package inkwell

import "embed"

// Catalogs holds the interface's catalogs (frontend/src/i18n/*.json), the same files the webview is built from:
// Go reads its own texts and negotiates the language from them (docs/plans/2026-11-29-i18n1b-language.md, L-4).
//
//go:embed frontend/src/i18n/*.json
var Catalogs embed.FS

// CatalogDir is the directory of [Catalogs] that holds the catalogs.
const CatalogDir = "frontend/src/i18n"
