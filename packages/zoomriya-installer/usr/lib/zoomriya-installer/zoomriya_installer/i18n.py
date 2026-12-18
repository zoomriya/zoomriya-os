"""The installer's words in the chosen language (gettext, domain
zoomriya-installer): English as written in the code, the others from the
package's po/ (scripts/i18n.py), compiled into /usr/share/locale.

_("…") gives the words in the language in use; N_("…") only marks words kept
in a list, translated with _() where they're shown."""

from __future__ import annotations

import gettext
import json
import os
from pathlib import Path

DOMAIN = "zoomriya-installer"
#: The package's translations, or ZOOMRIYA_LOCALEDIR's (scripts/preview-*.sh build them).
LOCALEDIR = os.environ.get("ZOOMRIYA_LOCALEDIR", "/usr/share/locale")
#: The languages offered, each named in itself: languages.json, the one list
#: (box-desktop.md §5, decided 13 November 2026), as Box Desktop's and the
#: agent's (scripts/i18n.py keeps them the same). server.py refuses the rest.
LANGUAGES = [
    (code, about["name"])
    for code, about in json.loads((Path(__file__).parent / "languages.json").read_text(encoding="utf-8")).items()
    if about["offered"]
]

_now: gettext.NullTranslations = gettext.NullTranslations()
#: The language in use.
language = "en"


def use(code: str) -> None:
    """From now on, words in this language; English for a hidden one, or where it has none."""
    global _now, language
    if code not in dict(LANGUAGES):
        code = "en"
    language = code
    _now = gettext.translation(DOMAIN, LOCALEDIR, languages=[code], fallback=True)


def _(text: str) -> str:
    return _now.gettext(text)


def N_(text: str) -> str:
    return text
