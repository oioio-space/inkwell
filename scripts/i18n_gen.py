#!/usr/bin/env python3
"""Writes the files made from the interface catalogs (I18N1-b, docs/plans/2026-11-29-i18n1b-language.md L-9, L-11).

- build/linux/io.github.oioio_space.Inkwell.desktop, from the desktop.* keys: each localized key unmarked in English,
  then `Key[tag]=` for every other complete catalog (Desktop Entry Specification, « Localized values for keys »);
- build/linux/io.github.oioio_space.Inkwell.metainfo.xml.in, the AppStream template that scripts/pkg/stage.sh fills
  with the releases (`@RELEASES@` kept), with `xml:lang` per catalog;
- internal/i18n/codes_gen.go, the Go error codes, one per error.* key.

The structure lives here, the words in the catalogs. A catalog is complete when its keys are exactly the source's
(fr.json): only complete catalogs are written, so adding one needs no code. `--check` writes nothing and fails when a
committed file differs from what this script would write.
"""
import argparse
import json
import pathlib
import sys
from xml.sax.saxutils import escape

ROOT = pathlib.Path(__file__).resolve().parent.parent
APP = "io.github.oioio_space.Inkwell"
CATALOGS = "frontend/src/i18n"
SOURCE = "fr"
DEFAULT = "en"  # the unmarked entry of the desktop file and of AppStream

DESKTOP_KEYS = (("Name", "desktop.name"), ("GenericName", "desktop.genericName"),
                ("Comment", "desktop.comment"), ("Keywords", "desktop.keywords"))
DESCRIPTION = ("desktop.description.1", "desktop.description.2")
FEATURES = ("desktop.feature.1", "desktop.feature.2", "desktop.feature.3")

DESKTOP_HEAD = "[Desktop Entry]\nType=Application\nVersion=1.5\n"
DESKTOP_TAIL = f"""Exec=inkwell %F
Icon={APP}
Terminal=false
StartupNotify=true
StartupWMClass={APP}
Categories=Office;WordProcessor;TextEditor;
MimeType=text/x-typst;text/markdown;text/csv;text/tab-separated-values;text/x-psv;
"""

METAINFO = f"""<?xml version="1.0" encoding="UTF-8"?>
<!-- Template: scripts/pkg/stage.sh replaces @RELEASES@ with the <release> entries taken from
     CHANGELOG.md (ADR 0025). Validate the result with `mise run pkg:lint`. -->
<component type="desktop-application">
  <id>{APP}</id>
  <metadata_license>CC0-1.0</metadata_license>
  <project_license>MPL-2.0</project_license>
  <name>Inkwell</name>
@SUMMARY@
  <description>
@DESCRIPTION@
    <ul>
@FEATURES@
    </ul>
  </description>
  <launchable type="desktop-id">{APP}.desktop</launchable>
  <provides>
    <binary>inkwell</binary>
    <mediatype>text/x-typst</mediatype>
    <mediatype>text/markdown</mediatype>
    <mediatype>text/csv</mediatype>
  </provides>
  <url type="homepage">https://github.com/oioio-space/inkwell</url>
  <url type="bugtracker">https://github.com/oioio-space/inkwell/issues</url>
  <developer id="io.github.oioio-space">
    <name>oioio-space</name>
  </developer>
  <content_rating type="oars-1.1"/>
  <branding>
    <color type="primary" scheme_preference="light">#99c1f1</color>
    <color type="primary" scheme_preference="dark">#1c71d8</color>
  </branding>
  <supports>
    <control>keyboard</control>
    <control>pointing</control>
    <control>touch</control>
  </supports>
  <requires>
    <display_length compare="ge">720</display_length>
  </requires>
  <releases>
@RELEASES@
  </releases>
</component>
"""


def catalogs(root):
    """The complete catalogs, by tag: those whose keys are exactly the source's."""
    found = {p.stem: json.loads(p.read_text()) for p in sorted((root / CATALOGS).glob("*.json"))}
    source = set(found[SOURCE])
    return {tag: cat for tag, cat in found.items() if set(cat) == source}


def order(cats):
    """The default first, then the other tags in code-point order (independent of the machine's locale)."""
    return [DEFAULT] + sorted(t for t in cats if t != DEFAULT)


def desktop(cats):
    lines = []
    for field, key in DESKTOP_KEYS:
        for tag in order(cats):
            value = cats[tag][key]
            if "\n" in value or "\\" in value:
                raise ValueError(f"{tag}.json: {key} holds a newline or a backslash")
            lines.append(f"{field}{'' if tag == DEFAULT else f'[{tag}]'}={value}")
    return DESKTOP_HEAD + "\n".join(lines) + "\n" + DESKTOP_TAIL


def lang(tag):
    return "" if tag == DEFAULT else f' xml:lang="{escape(tag)}"'


def metainfo(cats):
    tags = order(cats)
    summary = "\n".join(f"  <summary{lang(t)}>{escape(cats[t]['desktop.summary'])}</summary>" for t in tags)
    description = "\n".join(f"    <p{lang(t)}>{escape(cats[t][k])}</p>" for t in tags for k in DESCRIPTION)
    features = "\n".join(f"      <li{lang(t)}>{escape(cats[t][k])}</li>" for k in FEATURES for t in tags)
    return METAINFO.replace("@SUMMARY@", summary).replace("@DESCRIPTION@", description).replace("@FEATURES@", features)


def go_name(code):
    return "Code" + "".join(part[:1].upper() + part[1:] for part in code.split("-"))


def codes(cats):
    names = [k.removeprefix("error.") for k in cats[SOURCE] if k.startswith("error.")]
    width = max(len(go_name(c)) for c in names)
    consts = "\n".join(f'\t{go_name(c):<{width}} Code = "{c}"' for c in names)
    listed = "\n".join(f"\t{go_name(c)}," for c in names)
    return f"""// Code generated by scripts/i18n_gen.py; DO NOT EDIT.

package i18n

// The codes of the errors the webview writes, as its error.<code> message (rule L-9): one per error.* key of the
// source catalog.
const (
{consts}
)

// Codes lists every code, in the source catalog's order.
var Codes = []Code{{
{listed}
}}
"""


def outputs(root):
    cats = catalogs(root)
    return {
        f"build/linux/{APP}.desktop": desktop(cats),
        f"build/linux/{APP}.metainfo.xml.in": metainfo(cats),
        "internal/i18n/codes_gen.go": codes(cats),
    }


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--check", action="store_true", help="write nothing; fail when a committed file differs")
    parser.add_argument("--root", type=pathlib.Path, default=ROOT)
    args = parser.parse_args(argv)
    stale = []
    for rel, text in outputs(args.root).items():
        path = args.root / rel
        if args.check:
            if not path.is_file() or path.read_text() != text:
                stale.append(rel)
        else:
            path.write_text(text)
    if stale:
        print(f"i18n_gen: not what the catalogs give, run scripts/i18n_gen.py: {', '.join(stale)}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
