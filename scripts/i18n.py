#!/usr/bin/python3 -I
"""Our screens' translations (gettext), with Python alone: no gettext tools
needed to build.

    scripts/i18n.py extract PACKAGE   # packages/PACKAGE/po/<lang>.po, from its _("…") and N_("…")
    scripts/i18n.py compile PO MO     # one translation, as gettext reads it
    scripts/i18n.py check [PACKAGE]   # what each language still lacks
    scripts/i18n.py locales DIR       # every package's, compiled under DIR, for the previews
    scripts/i18n.py words PO-DIR OUT-DIR  # the offered languages for a web page, as JSON
    scripts/i18n.py start de          # a new language: its files, to translate
    scripts/i18n.py offer de          # offers it on the box, once translated
    scripts/i18n.py hide de           # takes it off the menus again

Extract keeps every translation already made, adds the new words untranslated,
and drops words the code no longer has. A translation still to be checked by a
native speaker is marked "fuzzy", as gettext does, and is used all the same.
A language needs no other code: its line in languages.json (its name and plural
forms) and its po files.
"""

from __future__ import annotations

import ast
import gettext
import json
import re
import struct
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
#: The one list of languages (name, plural forms, offered or not): the same
#: file wherever a program needs it, kept the same by ``save``.
LISTS = [ROOT / "packages" / where / "languages.json" for where in (
    "box-desktop/src", "zoomriya-agent/src",
    "zoomriya-installer/usr/lib/zoomriya-installer/zoomriya_installer",
)]
ALL: dict[str, dict] = json.loads(LISTS[0].read_text(encoding="utf-8"))
#: Kept up to date beside English: those offered. Other po files stay as they are.
LANGUAGES = [code for code, about in ALL.items() if about["offered"] and code != "en"]
#: Each language's plural forms (gettext's): how many, and which one for n.
PLURALS = {code: (about["forms"], about["plural"]) for code, about in ALL.items()}
#: Between the forms of one translation, here only; never in a file.
FORM = "\0"
#: English singular -> English plural, for the words that go with a number.
_plurals: dict[str, str] = {}
#: Where each package's Python is.
SOURCES = {
    "zoomriya-installer": "usr/lib/zoomriya-installer/zoomriya_installer",
}
#: Where each web page's TypeScript and Svelte are: _("…") and N_("…") with
#: one plain string, as in the Python.
WEB_SOURCES = {
    "box-desktop": "web/src",
    # The installer's page lives with Box Desktop's (it shares its parts);
    # its words are the installer's, with its Python's (the drives, the install).
    "zoomriya-installer": "../box-desktop/web/src/installer",
}
_JS_CALL = re.compile(r"""(?<![\w$.])N?_\(\s*('(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*")\s*\)""")
_STRING = r"""('(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*")"""
_JS_PLURAL = re.compile(rf"(?<![\w$.])_n\([^;]{{1,300}}?,\s*{_STRING},\s*{_STRING}\s*[,)]", re.DOTALL)
_GO_CALL = re.compile(r'\bN_\(("(?:[^"\\\n]|\\.)*")\)')
_JS_ESCAPES = {"n": "\n", "t": "\t", "\\": "\\", "'": "'", '"': '"'}


def js_string(literal: str) -> str:
    """A JavaScript string literal's text."""
    return re.sub(r"\\(.)", lambda m: _JS_ESCAPES.get(m.group(1), m.group(1)), literal[1:-1])


def found_web_words(package: str) -> dict[str, list[str]]:
    words: dict[str, list[str]] = {}
    source = ROOT / "packages" / package / WEB_SOURCES[package]
    for path in sorted(list(source.rglob("*.ts")) + list(source.rglob("*.svelte"))):
        if path.name.endswith(".test.ts"):
            continue
        # Another package's page in the same folder (the installer's in Box Desktop's).
        nested = [(ROOT / "packages" / other / where).resolve() for other, where in WEB_SOURCES.items()
                  if other != package]
        if any(inner != source.resolve() and inner.is_relative_to(source.resolve())
               and path.resolve().is_relative_to(inner) for inner in nested):
            continue
        text = path.read_text()
        for match in [*_JS_CALL.finditer(text), *_JS_PLURAL.finditer(text)]:
            start = text.rfind("\n", 0, match.start()) + 1
            if text[start:match.start()].lstrip().startswith(("//", "*", "/*")):
                continue  # a comment that names _("…"), as the Python's docstrings do
            line = text.count("\n", 0, match.start()) + 1
            rel = path.relative_to(source.resolve()) if path.is_relative_to(source.resolve()) else path.relative_to(source)
            original = js_string(match.group(1))
            if match.re is _JS_PLURAL:
                _plurals[original] = js_string(match.group(2))
            words.setdefault(original, []).append(f"{rel}:{line}")
    return words


def found_words(package: str) -> dict[str, list[str]]:
    """Every _("…") and N_("…") with a plain string, and where it is."""
    words: dict[str, list[str]] = {}
    if package in WEB_SOURCES:
        words = found_web_words(package)
        # The same program's Go: N_("…") there, said through its tr().
        for path in sorted((ROOT / "packages" / package / "src").glob("*.go")):
            text = path.read_text()
            for match in _GO_CALL.finditer(text):
                words.setdefault(json.loads(match.group(1)), []).append(
                    f"{path.name}:{text.count(chr(10), 0, match.start()) + 1}")
        if package not in SOURCES:
            return words
    source = ROOT / "packages" / package / SOURCES[package]
    for path in sorted(source.glob("*.py")):
        tree = ast.parse(path.read_text(), str(path))
        for node in ast.walk(tree):
            if (isinstance(node, ast.Call) and isinstance(node.func, ast.Name)
                    and node.func.id in ("_", "N_") and len(node.args) == 1
                    and isinstance(node.args[0], ast.Constant) and isinstance(node.args[0].value, str)):
                words.setdefault(node.args[0].value, []).append(f"{path.name}:{node.lineno}")
    return words


def quote(text: str) -> str:
    return '"' + text.replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n").replace("\t", "\\t") + '"'


def unquote(text: str) -> str:
    return ast.literal_eval(text)


def read_po(path: Path) -> dict[str, tuple[str, bool]]:
    """A .po file's translations: {original: (translation, fuzzy)}; plural
    forms are one translation, separated by FORM."""
    found: dict[str, tuple[str, bool]] = {}
    if not path.exists():
        return found
    fuzzy, field, parts = False, "", {"msgid": "", "msgstr": ""}

    def keep() -> None:
        if parts["msgid"]:
            found[parts["msgid"]] = (parts["msgstr"], fuzzy)

    for line in path.read_text().splitlines() + [""]:
        line = line.strip()
        if not line:
            keep()
            fuzzy, field, parts = False, "", {"msgid": "", "msgstr": ""}
        elif line.startswith("#,") and "fuzzy" in line:
            fuzzy = True
        elif line.startswith("#"):
            continue
        elif line.startswith("msgid_plural "):
            field = "msgid_plural"
            parts[field] = unquote(line.partition(" ")[2])
        elif line.startswith("msgstr["):
            field = "msgstr"
            parts[field] += ("" if "[0]" in line else FORM) + unquote(line.partition(" ")[2])
        elif line.startswith(("msgid ", "msgstr ")):
            field, _, rest = line.partition(" ")
            parts[field] = unquote(rest)
        elif line.startswith('"') and field:
            parts[field] += unquote(line)
    return found


def write_po(path: Path, package: str, lang: str, words: dict[str, list[str]],
             done: dict[str, tuple[str, bool]]) -> None:
    lines = [f"# {package}: {lang}. Made by scripts/i18n.py extract; translate the empty msgstr.",
             "# \"fuzzy\": a draft still to be checked by a native speaker.",
             'msgid ""',
             'msgstr ""',
             quote("Content-Type: text/plain; charset=UTF-8\n"),
             quote(f"Language: {lang}\n"),
             quote("Plural-Forms: nplurals={}; plural={};\n".format(*PLURALS[lang])),
             ""]
    for original, where in words.items():
        translation, fuzzy = done.get(original, ("", False))
        lines.append("#: " + " ".join(where))
        if fuzzy:
            lines.append("#, fuzzy")
        lines.append("msgid " + quote(original))
        if original in _plurals:
            lines.append("msgid_plural " + quote(_plurals[original]))
            forms = translation.split(FORM)
            if len(forms) != PLURALS[lang][0]:
                forms = [""] * PLURALS[lang][0]
            lines += [f"msgstr[{i}] {quote(form)}" for i, form in enumerate(forms)]
        else:
            lines.append("msgstr " + quote(translation))
        lines.append("")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n".join(lines))


def extract(package: str) -> None:
    words = found_words(package)
    for lang in LANGUAGES:
        path = ROOT / "packages" / package / "po" / f"{lang}.po"
        write_po(path, package, lang, words, read_po(path))
    print(f"{package}: {len(words)} texts")


def compile_po(po: Path, mo: Path) -> None:
    """GNU's .mo: a header, the originals' and translations' tables, then the texts."""
    entries = {k: v for k, (v, _f) in read_po(po).items() if v}
    entries[""] = "Content-Type: text/plain; charset=UTF-8\n"
    keys = sorted(entries)
    ids = [k.encode() for k in keys]
    strs = [entries[k].encode() for k in keys]
    start = 7 * 4 + 16 * len(keys)
    offsets, blob = [], b""
    for text in ids + strs:
        offsets.append((len(text), start + len(blob)))
        blob += text + b"\0"
    head = struct.pack("Iiiiiii", 0x950412DE, 0, len(keys), 7 * 4, 7 * 4 + 8 * len(keys), 0, 0)
    tables = b"".join(struct.pack("ii", *o) for o in offsets[:len(keys)])
    tables += b"".join(struct.pack("ii", *o) for o in offsets[len(keys):])
    mo.parent.mkdir(parents=True, exist_ok=True)
    mo.write_bytes(head + tables + blob)


def write_json(out: Path, po: Path) -> None:
    """A web page's words in one language: {English: translation}, or its
    plural forms as a list. Like compile, drafts are used and untranslated
    words left out, so the page shows them in English."""
    words: dict[str, str | list[str]] = {}
    for original, (said, _fuzzy) in read_po(po).items():
        if all(said.split(FORM)):
            words[original] = said.split(FORM) if FORM in said else said
    # "" says which form each number up to 199 takes, so the page needs no
    # rule as code.
    form = gettext.c2py(PLURALS[po.stem][1])  # type: ignore[attr-defined]
    words[""] = "".join(str(form(n)) for n in range(200))
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(dict(sorted(words.items())), ensure_ascii=False, separators=(",", ":")) + "\n")


def complete(translation: str, original: str, lang: str) -> bool:
    forms = translation.split(FORM)
    return all(forms) and (original not in _plurals or len(forms) == PLURALS[lang][0])


def check(package: str) -> int:
    """What each language lacks; how many texts, in all."""
    lacking = 0
    words = found_words(package)
    for lang in LANGUAGES:
        done = read_po(ROOT / "packages" / package / "po" / f"{lang}.po")
        missing = [w for w in words if not complete(done.get(w, ("", False))[0], w, lang)]
        drafts = sum(1 for w in words if done.get(w, ("", False))[1])
        print(f"{lang}: {len(words) - len(missing)}/{len(words)} translated, {drafts} drafts to check")
        lacking += len(missing)
    return lacking


def save() -> None:
    lines = [f"\t{json.dumps(code)}: " + json.dumps(about, ensure_ascii=False).replace("{", "{ ").replace("}", " }")
             for code, about in ALL.items()]
    for path in LISTS:
        path.write_text("{\n" + ",\n".join(lines) + "\n}\n", encoding="utf-8")


def language(step: str, code: str) -> int:
    """start, offer or hide one language."""
    global LANGUAGES  # this one alone, for extract() and check()
    if code not in ALL or code == "en":
        print(f"Add {code!r} to {LISTS[0].relative_to(ROOT)} first: its name, how many plural "
              'forms it has and its gettext rule, "offered": false.', file=sys.stderr)
        return 1
    if step == "hide":
        ALL[code]["offered"] = False
    else:
        LANGUAGES = [code]
        for package in WEB_SOURCES:
            extract(package)
        lacking = sum(check(package) for package in WEB_SOURCES)
        if step == "start":
            print(f"{lacking} texts to translate: the empty msgstr in packages/*/po/{code}.po")
        elif lacking:
            print(f"Not offered yet: {lacking} texts still lack {code}.", file=sys.stderr)
            return 1
        else:
            ALL[code]["offered"] = True
    save()
    return 0


def main() -> int:
    match sys.argv[1:]:
        case ["extract", package]:
            extract(package)
        case ["compile", po, mo]:
            compile_po(Path(po), Path(mo))
        case ["words", folder, out]:
            for lang in LANGUAGES:
                write_json(Path(out) / f"{lang}.json", Path(folder) / f"{lang}.po")
        case ["start" | "offer" | "hide" as step, code]:
            return language(step, code)
        case ["check", *packages]:
            if len({path.read_bytes() for path in LISTS}) != 1:
                print("The languages.json files differ", file=sys.stderr)
                return 1
            return 1 if sum([check(package) for package in packages or WEB_SOURCES]) else 0
        case ["locales", out]:
            for package in SOURCES:
                for po in sorted((ROOT / "packages" / package / "po").glob("*.po")):
                    compile_po(po, Path(out) / po.stem / "LC_MESSAGES" / f"{package}.mo")
        case _:
            print(__doc__, file=sys.stderr)
            return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
