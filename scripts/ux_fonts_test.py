"""The bundled interface fonts cover every character the interface writes (block UX1-0b2,
docs/plans/2026-12-01-ux10b2-bundled-fonts.md): every catalog and the pseudo-locales' letters and markers. A
character a font lacks falls back to each platform's own font, which is the cross-platform difference the bundled
fonts remove. Reads each font's character set with fontconfig's fc-query (on the CI runner and the workstations)."""

import json
import pathlib
import re
import shutil
import subprocess
import unicodedata
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
FONTS = ROOT / "frontend/src/theme/fonts"
PSEUDO = ROOT / "frontend/src/ux/pseudo.ts"
CATALOGS = sorted((ROOT / "frontend/src/i18n").glob("*.json"))  # every catalog present, each new language included


def charset(font):
    """The code points of FONT, from fc-query's « %{charset} » ranges (hexadecimal, « a-b » or « a »)."""
    out = subprocess.run(["fc-query", "--format=%{charset}\n", str(font)], capture_output=True, text=True, check=True)
    points = set()
    for part in out.stdout.split("\n", 1)[0].split():
        a, _, b = part.partition("-")
        points.update(range(int(a, 16), int(b or a, 16) + 1))
    return points


def needed(text):
    """The characters of TEXT a font must draw: neither controls, nor spaces, nor default-ignorable marks."""
    return {c for c in text if unicodedata.category(c)[0] not in "CZ"}


def pseudo_characters():
    src = PSEUDO.read_text()
    accented = re.search(r'const ACCENTED = \[\.\.\."([^"]+)"\]', src)
    markers = re.findall(r'export const (?:OPEN|CLOSE) = "(.)";', src)
    if not accented or len(markers) != 2:
        raise AssertionError("pseudo.ts no longer declares ACCENTED, OPEN and CLOSE as this test reads them")
    return needed(accented.group(1) + "".join(markers))


def catalog_characters():
    if len(CATALOGS) < 2:
        raise AssertionError(f"expected the catalogs in frontend/src/i18n, found {CATALOGS}")
    chars = set()
    for path in CATALOGS:
        for value in json.loads(path.read_text()).values():
            chars |= needed(re.sub(r"\{[^{}]*\}", "", value))  # placeholders are filled by data, not drawn as such
    return chars


@unittest.skipUnless(shutil.which("fc-query"), "platform: fontconfig's fc-query is absent")
class BundledFontsCoverTest(unittest.TestCase):
    def missing(self, font, chars):
        have = charset(FONTS / font)
        return "".join(sorted(c for c in chars if ord(c) not in have))

    def test_ux1_0b2_sans_covers_catalogs_and_pseudo_locales(self):
        chars = catalog_characters() | pseudo_characters()
        for weight in ("400-normal", "600-normal", "700-normal", "800-normal", "400-italic"):
            self.assertEqual(self.missing(f"adwaita-sans-latin-{weight}.woff2", chars), "", weight)

    def test_ux1_0b2_mono_covers_pseudo_locales(self):
        for weight in ("400-normal", "700-normal"):
            self.assertEqual(self.missing(f"adwaita-mono-latin-{weight}.woff2", pseudo_characters()), "", weight)

    def test_ux1_0b2_markers_are_drawn_by_the_font(self):
        self.assertEqual(pseudo_characters() & {"⟦", "⟧"}, set(), "⟦ ⟧ are absent from Adwaita Sans")


if __name__ == "__main__":
    unittest.main()
