"""What the docling and docling-rs plugins do alike around a document's
reader. This file is the same in both: docling-rs/scripts/test.sh compares
them.

Before the reader, a Word document with macros, or a template, becomes a
plain docx without them (plain_word), its footnotes and endnotes get a mark
where the text calls them (mark_notes), and the pages of an image become
those of a PDF (image_pdf). After it the notes, which the
reader gives apart from the text, go back to their marks as markdown
footnotes (take_notes, place_notes), and what the markdown leaves out is
said in words (left_out, lost_pages, bounded)."""

from __future__ import annotations

import copy
import html
import logging
import pathlib
import re
import shutil
import warnings
import zipfile

log = logging.getLogger("gosidian-documents")


class ConvertError(Exception):
    """A document the plugin cannot convert, said to the caller."""


def one_line(text: str) -> str:
    return " ".join((text or "").split())


def _escaped(text: str) -> str:
    return html.escape(re.sub(r"(?<!\\)_", r"\_", text), quote=False)


def md_text(text: str) -> str:
    """A line of text in markdown (a slide's title, a note), escaped as
    docling escapes the text it writes."""
    return _escaped(one_line(text))


def _as_text(s: str) -> str:
    """A line of markdown that would read as a heading, a list item or a
    rule, as the text it is."""
    m = re.match(r"(#{1,6}|[-+*]|\d{1,9}[.)])(?=\s|$)", s)
    if m:
        mark = m.group(1)
        s = (mark[:-1] + "\\" + mark[-1] if mark[0].isdigit() else "\\" + mark) + s[len(mark):]
    elif re.fullmatch(r"[-=_*](?: *[-=_*]){2,}", s):
        s = "\\" + s
    return s


def md_line(text: str) -> str:
    """A line of a picture's text in markdown: escaped as docling escapes
    its text, and not read as a heading, a list item or a rule."""
    return _as_text(md_text(text))


# --- Word documents -------------------------------------------------------

# A part of a Word document larger than this is not read here.
WORD_XML_MAX = 64 << 20

# The Word documents of 2007 and after, by the kind of their main part: a
# docx, one with macros, a template, a template with macros.
WORD_MAIN = (
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml",
    "application/vnd.ms-word.document.macroEnabled.main+xml",
    "application/vnd.openxmlformats-officedocument.wordprocessingml.template.main+xml",
    "application/vnd.ms-word.template.macroEnabledTemplate.main+xml",
)


def _xml(data: bytes):
    from lxml import etree

    return etree.fromstring(data, etree.XMLParser(resolve_entities=False, no_network=True))


def _bytes(root) -> bytes:
    from lxml import etree

    return etree.tostring(root, xml_declaration=True, encoding="UTF-8", standalone=True)


def _rewritten(z: zipfile.ZipFile, folder: pathlib.Path, name: str, changed: dict[str, bytes], dropped=()) -> pathlib.Path:
    """A copy of a document's zip with some parts changed or dropped."""
    folder.mkdir(exist_ok=True)
    path = folder / name
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as out:
        for info in z.infolist():
            if info.filename in changed:
                out.writestr(info.filename, changed[info.filename])
            elif info.filename not in dropped:
                same = zipfile.ZipInfo(info.filename)
                same.compress_type, same.file_size = zipfile.ZIP_DEFLATED, info.file_size
                with z.open(info) as part, out.open(same, "w") as to:
                    shutil.copyfileobj(part, to, 1 << 20)
    return path


def _part_kinds(z: zipfile.ZipFile):
    """The kinds of a document's parts, as [Content_Types].xml gives them:
    its tree, and the kind of a part by its name."""
    root = _xml(z.read("[Content_Types].xml"))
    named, endings = {}, {}
    for el in root:
        kind = el.get("ContentType", "")
        if el.get("PartName"):
            named[el.get("PartName").lstrip("/").lower()] = kind
        elif el.get("Extension"):
            endings[el.get("Extension").lower()] = kind
    return root, lambda name: named.get(name.lower()) or endings.get(name.rsplit(".", 1)[-1].lower(), "")


def plain_word(path: pathlib.Path, into: str) -> pathlib.Path | None:
    """A Word document with macros, or a template, as a plain docx in the
    folder into: its main part under a docx's kind, its macros not in it.
    They are neither run nor read. path itself for any other docx, None for
    a file that is not a Word document of 2007 or after."""
    try:
        with zipfile.ZipFile(path) as z:
            root, kind_of = _part_kinds(z)
            mains = [el for el in root if el.get("ContentType") in WORD_MAIN]
            if not mains:
                return None
            macros = {n for n in z.namelist() if "vba" in kind_of(n).lower()}
            if not macros and all(el.get("ContentType") == WORD_MAIN[0] for el in mains):
                return path
            for el in list(root):
                if el in mains:
                    el.set("ContentType", WORD_MAIN[0])
                elif "vba" in el.get("ContentType", "").lower():
                    root.remove(el)
            changed = {"[Content_Types].xml": _bytes(root)}
            for name in z.namelist():
                if not name.endswith(".rels"):
                    continue
                folder, _, last = name.rpartition("_rels/")
                if folder + last.removesuffix(".rels") in macros:
                    macros.add(name)
                    continue
                rels = _xml(z.read(name))
                gone = [r for r in rels if "vba" in r.get("Type", "").lower()]
                if gone:
                    for r in gone:
                        rels.remove(r)
                    changed[name] = _bytes(rels)
            return _rewritten(z, pathlib.Path(into) / "plain", path.stem + ".docx", changed, macros)
    except Exception as e:  # not a zip, or one cut short
        log.warning("a Word document could not be opened: %s", type(e).__name__)
        return None


# A note's mark in the text and before each paragraph of the note: letters
# of the private use area, which no document has, around the note's label.
# It is as long as the [^label] that takes its place, so that a table keeps
# its columns aligned.
_OPEN, _CLOSE = chr(0xE000) + chr(0xE001), chr(0xE002)
_MARK = re.compile(_OPEN + r"(e?\d+)" + _CLOSE)


def _mark(label: str) -> str:
    return _OPEN + label + _CLOSE


# What a line of markdown begins with before its text.
_LINE_START = re.compile(r"[\s>]*(?:[-*+]|\d+[.)]|#{1,6})?|.*\|", re.S)


def _called(text: str, call) -> str:
    """A text with call(label) in place of each mark, and of the space that
    a reader puts before one when it parts it from its word."""
    out, at = [], 0
    for m in _MARK.finditer(text):
        before = text[at:m.start()]
        line = text[text.rfind("\n", 0, m.start()) + 1 : m.start()].rstrip(" ")
        out += [before if _LINE_START.fullmatch(line) else before.rstrip(" "), call(m.group(1))]
        at = m.end()
    return "".join([*out, text[at:]])


def unmarked(text: str) -> str:
    """A text without the marks of the notes (a title, a caption)."""
    return _called(text or "", lambda label: "")


def mark_notes(path: pathlib.Path, into: str) -> pathlib.Path:
    """A copy, in the folder into, of a docx whose footnotes and endnotes are
    marked, in the text where it calls them and in the notes themselves:
    its reader gives the notes after the text, without their places. path
    itself when it has none. The footnotes are 1, 2, 3 and the endnotes e1,
    e2, e3, in the order of the text. A note nothing calls, which Word does
    not show, goes."""
    try:
        with zipfile.ZipFile(path) as z:
            _, kind_of = _part_kinds(z)
            sizes = {i.filename: i.file_size for i in z.infolist()}
            main = next((n for n in sizes if kind_of(n) == WORD_MAIN[0]), "")
            parts = {kind: n for kind in ("footnote", "endnote") for n in sizes if kind_of(n).endswith(f"wordprocessingml.{kind}s+xml")}
            if not main or not parts or max(sizes[n] for n in (main, *parts.values())) > WORD_XML_MAX:
                return path
            changed, labels = {}, {}
            data = z.read(main)
            if b"noteReference" in data:
                root = _xml(data)
                _mark_calls(root, labels)
                changed[main] = _bytes(root)
            for kind, name in parts.items():
                root = _xml(z.read(name))
                if _mark_bodies(root, kind, labels):
                    changed[name] = _bytes(root)
            if not any(n in changed for n in parts.values()):
                return path
            return _rewritten(z, pathlib.Path(into) / "marked", path.name, changed)
    except Exception as e:  # the notes come out without their places
        log.warning("the notes of a Word document could not be marked: %s", type(e).__name__)
        return path


def _mark_calls(root, labels: dict[tuple[str, str], str]) -> None:
    from lxml import etree

    w = "{%s}" % etree.QName(root).namespace
    deleted = {w + "del", w + "moveFrom"}
    seen = {"footnote": 0, "endnote": 0}
    for call in list(root.iter(w + "footnoteReference", w + "endnoteReference")):
        if any(a.tag in deleted for a in call.iterancestors()):
            continue
        kind = etree.QName(call).localname.removesuffix("Reference")
        key = (kind, call.get(w + "id"))
        if key not in labels:
            seen[kind] += 1
            labels[key] = ("e" if kind == "endnote" else "") + str(seen[kind])
        run = call.getparent()
        if call.get(w + "customMarkFollows") in ("1", "true", "on"):
            for own in list(call.itersiblings(w + "t", w + "sym")):
                run.remove(own)
        text = etree.Element(w + "t")
        text.text = _mark(labels[key])
        run.replace(call, text)
        # Under the format of the word it follows, not its own (raised, and
        # small), which would part it from that word.
        if len(run) == 2 and run[0].tag == w + "rPr":
            run.remove(run[0])
        before = run.getprevious()
        style = before.find(w + "rPr") if len(run) == 1 and before is not None and before.tag == w + "r" else None
        if style is not None:
            run.insert(0, copy.deepcopy(style))


def _mark_bodies(root, kind: str, labels: dict[tuple[str, str], str]) -> bool:
    from lxml import etree

    w = "{%s}" % etree.QName(root).namespace
    changed = False
    for note in list(root.iter(w + kind)):
        if note.get(w + "type", "normal") != "normal":
            continue  # the line over the notes
        changed = True
        label = labels.get((kind, note.get(w + "id")))
        if label is None:
            note.getparent().remove(note)
            continue
        for p in list(note.iter(w + "p")):
            run = etree.Element(w + "r")
            first = next((r for r in p.iter(w + "r") if r.find(w + "t") is not None), None)
            if first is not None and first.find(f"{w}rPr/{w}vanish") is not None:
                etree.SubElement(etree.SubElement(run, w + "rPr"), w + "vanish")
            etree.SubElement(run, w + "t").text = _mark(label)
            p.insert(1 if len(p) and p[0].tag == w + "pPr" else 0, run)
    return changed


def take_notes(doc) -> tuple[dict[str, list[str]], list[list[str]]]:
    """The footnotes and endnotes a Word document's reader gives apart from
    the text: by the label of their mark, each its paragraphs in markdown,
    and those without a mark, whose place is not known."""
    from docling_core.types.doc import ContentLayer, DocItemLabel, InlineGroup

    whole: dict[str, str] = {}
    for item in doc.texts:
        if item.label != DocItemLabel.FOOTNOTE or item.content_layer != ContentLayer.FURNITURE:
            continue
        # A note with links is a group of texts.
        group = item.parent.resolve(doc) if item.parent else None
        key = group.self_ref if isinstance(group, InlineGroup) else item.self_ref
        text = _escaped(item.text)
        if item.hyperlink and unmarked(text).strip():
            url = re.sub(r"[\s()<>]", lambda m: "%%%02X" % ord(m.group()), str(item.hyperlink))
            marks = "".join(m.group() for m in _MARK.finditer(text))
            text = f"{marks}[{unmarked(text)}]({url})"
        whole[key] = whole.get(key, "") + text
    notes, loose = {}, []
    for text in whole.values():
        pieces = _MARK.split(text)
        paragraphs = [_as_text(p) for p in (one_line(x) for x in pieces[::2]) if p]
        if paragraphs and len(pieces) > 1:
            notes[pieces[1]] = paragraphs
        elif paragraphs:
            loose.append(paragraphs)
    return notes, loose


def place_notes(md: str, notes: dict[str, list[str]], loose: list[list[str]]) -> tuple[str, list[str]]:
    """The markdown with its notes as footnotes, [^1] where the text calls
    one and [^1]: with its text at the end, and what to say of them. A note
    without a place is called at the end of the text: one that nothing calls
    is not shown."""
    notes, placed = dict(notes), set()

    def call(label: str) -> str:
        if label not in notes:
            return ""  # an empty note
        placed.add(label)
        return f"[^{label}]"

    md = _called(md, call)
    if not notes and not loose:
        return md, []
    n = max((int(label) for label in notes if label.isdigit()), default=0)
    notes.update((str(n + i), note) for i, note in enumerate(loose, 1))
    order = sorted(notes, key=lambda label: (label.startswith("e"), int(label.lstrip("e"))))
    lost = [label for label in order if label not in placed]
    out = [md.rstrip(), " ".join(f"[^{label}]" for label in lost)]
    out += ["\n\n    ".join([f"[^{label}]: {notes[label][0]}", *notes[label][1:]]) for label in order]
    said = [f"{_count(len(lost), 'footnote or endnote', 'footnotes or endnotes')} called at the end of the text: "
            f"{'its place is' if len(lost) == 1 else 'their places are'} not known"] if lost else []
    return "\n\n".join(x for x in out if x) + "\n", said


# --- pictures as pages ----------------------------------------------------

# The most pixels of a page, docling's own limit on a photo.
IMAGE_MAX_PIXELS = 89_478_485
# The longer side of an A4 sheet, in points: a picture's page, when the file
# does not say how large it is.
A4_PT = 842


# What Pillow says of an image cut short, or no image inside.
_DAMAGED = (OSError, SyntaxError, EOFError, ValueError)


def _damaged(name: str, page: int, e: Exception) -> ConvertError:
    return ConvertError(f"{name}: page {page} of the image is damaged or cut short ({one_line(str(e))[:100]}): scan or save it again")


def _opened(path: pathlib.Path, name: str):
    from PIL import Image

    try:
        with warnings.catch_warnings():
            warnings.simplefilter("ignore", Image.DecompressionBombWarning)
            return Image.open(path)
    except Image.DecompressionBombError:
        raise ConvertError(f"{name}: over {IMAGE_MAX_PIXELS / 1e6:.0f} million pixels: scan it at a lower resolution") from None
    except _DAMAGED:
        raise ConvertError(f"{name}: not an image, whatever its name says, or a damaged one") from None


def image_pages(path: pathlib.Path, name: str, first: int) -> tuple[int, bool]:
    """An image's pages, and whether one of the first has samples of 32
    bits, whose white the file does not say: docling reads one from 0 to 1
    as black. One too large, or damaged, fails here."""
    n, deep = 0, False
    with _opened(path, name) as img:
        try:
            pages = getattr(img, "n_frames", 1)
            for n in range(1, min(pages, first) + 1):
                img.seek(n - 1)
                if img.width * img.height > IMAGE_MAX_PIXELS:
                    raise ConvertError(f"{name}: page {n} is {img.width} x {img.height} pixels, over {IMAGE_MAX_PIXELS / 1e6:.0f} million: "
                                       "scan it at a lower resolution")
                deep = deep or img.mode in ("I", "F")
        except _DAMAGED as e:
            raise _damaged(name, n, e) from None
        return pages, deep


def _page(img):
    """An image's frame as the page it shows: turned as its EXIF says, 16
    and 32 bits a sample brought to 8 (Pillow would cut them, and a grey
    scan come out white or black), on white where it is transparent; and
    its dots to the inch, across and down."""
    from PIL import Image, ImageOps

    try:
        x, y = (float(v) for v in img.info.get("dpi", (0, 0)))
    except (TypeError, ValueError, ZeroDivisionError):
        x = y = 0.0
    if img.getexif().get(0x0112, 1) != 1:
        turned = ImageOps.exif_transpose(img)
        if turned.size != img.size:
            x, y = y, x
        img = turned
    # 72 is what a program writes when it does not know.
    if not 72 < min(x, y) <= max(x, y) <= 1200:
        x = y = max(img.size) * 72 / A4_PT
    if img.mode.startswith("I;16"):
        img = img.convert("I").point(lambda v: v * (1 / 256)).convert("L")
    elif img.mode in ("I", "F"):
        # 32 bits a sample say nothing of their white: the first of these
        # that holds the page's lightest point.
        top = img.getextrema()[1]
        white = next((w for w in (1, 255, 65535) if top <= w), top)
        img = img.convert("F").point(lambda v: v * (255 / white) + 0).convert("L")
    if img.has_transparency_data:
        img = img.convert("RGBA")
        page = Image.new("RGBA", img.size, "white")
        page.alpha_composite(img)
        img = page
    return img if img.mode in ("1", "L", "RGB") else img.convert("RGB"), (x, y)


def image_pdf(path: pathlib.Path, name: str, into: str, first: int) -> pathlib.Path:
    """The first pages of an image as a PDF in the folder into, one at a
    time: a scan of many pages would not fit in memory."""
    pdf = pathlib.Path(into) / "image.pdf"
    with _opened(path, name) as img:
        for n in range(1, first + 1):
            try:
                img.seek(n - 1)
                img.load()
                page, dpi = _page(img)
            except _DAMAGED as e:
                raise _damaged(name, n, e) from None
            # One bit a point is packed without loss, the rest as a JPEG.
            page.save(pdf, "PDF", dpi=dpi, append=n > 1, **({} if page.mode == "1" else {"quality": 95}))
    return pdf


# --- what is left out -----------------------------------------------------

# The most warnings of a document, and the longest one.
WARNINGS_MAX, WARNING_CHARS = 10, 200


def _count(n: int, one: str, many: str) -> str:
    return f"{n} {one if n == 1 else many}"


def _numbers(numbers) -> str:
    """Page numbers in few words: 2, 5-9 and 12 more."""
    runs: list[list[int]] = []
    for n in sorted(numbers):
        if runs and n == runs[-1][1] + 1:
            runs[-1][1] = n
        else:
            runs.append([n, n])
    said = ", ".join(str(a) if a == b else f"{a}-{b}" for a, b in runs[:10])
    more = sum(b - a + 1 for a, b in runs[10:])
    return said + (f" and {more} more" if more else "")


def _pages(numbers) -> str:
    return ("page " if len(numbers) == 1 else "pages ") + _numbers(numbers)


def lost_pages(doc, asked: int, failed=(), ocr: bool = True) -> list[str]:
    """What to say of the pages of a PDF or an image, asked of them read:
    those that failed or are not in the file, and those with nothing on
    them, which a damaged page and a blank one both give."""
    lost = (set(range(1, asked + 1)) - set(doc.pages)) | set(failed)
    seen = {p.page_no for item in (*doc.texts, *doc.tables, *doc.pictures) for p in item.prov}
    empty = set(doc.pages) - seen - lost
    said = []
    if lost:
        said.append(f"left out: {_pages(lost)}, which could not be read")
    if empty:
        said.append(f"nothing found on {_pages(empty)}: blank, or not readable" + ("" if ocr else " without ocr, which is off"))
    return said


def word_comments(path: pathlib.Path) -> list[str]:
    """What to say of the comments of a docx that goes to PDF, which prints
    none."""
    try:
        with zipfile.ZipFile(path) as z:
            _, kind_of = _part_kinds(z)
            return _comments(sum(len(re.findall(rb"<w:comment\s", z.read(i))) for i in z.infolist()
                                 if kind_of(i.filename).endswith("wordprocessingml.comments+xml") and i.file_size <= WORD_XML_MAX))
    except Exception as e:
        log.warning("the comments of a Word document could not be counted: %s", type(e).__name__)
        return []


def _comments(n: int) -> list[str]:
    return [f"left out: {_count(n, 'comment', 'comments')}"] if n else []


def left_out(doc) -> list[str]:
    """What to say of a document's parts that its markdown leaves out: its
    hidden sheets, slides and text, its comments. To be asked before the
    markdown is made of it."""
    from docling_core.types.doc import ContentLayer, GroupLabel

    said = []
    sheets = [g for g in doc.groups if g.label == GroupLabel.SHEET]
    hidden = [one_line(g.name.removeprefix("sheet: ")) for g in sheets if g.content_layer == ContentLayer.INVISIBLE and g.children]
    if hidden:
        names = ", ".join(n if len(n) <= 30 else n[:29] + "…" for n in hidden[:4])
        more = f" and {len(hidden) - 4} more" if len(hidden) > 4 else ""
        said.append(f"left out: {_count(len(hidden), 'hidden sheet', 'hidden sheets')} ({names}{more})")
    if not sheets:
        items = (*doc.texts, *doc.tables, *doc.pictures)
        shown = {i.prov[0].page_no for i in items if i.prov and i.content_layer == ContentLayer.BODY}
        unseen = [i for i in items if i.content_layer == ContentLayer.INVISIBLE]
        slides = {i.prov[0].page_no for i in unseen if i.prov} - shown
        if slides:
            said.append(f"left out: {_count(len(slides), 'hidden slide', 'hidden slides')} ({_numbers(slides)})")
        texts = [i for i in unseen if one_line(getattr(i, "text", "")) and not (i.prov and i.prov[0].page_no in slides)]
        if texts:
            said.append(f"left out: {_count(len(texts), 'hidden text', 'hidden texts')}")
    return said + _comments(sum(len(g.children) for g in doc.groups if g.label == GroupLabel.COMMENT_SECTION))


def missed(picture) -> bool:
    """Whether a picture without a file is a loss: a chart whose numbers are
    in the markdown, as a table, is not."""
    return not getattr(picture.meta, "tabular_chart", None)


def lost_pictures(n: int) -> list[str]:
    return [f"left out: {_count(n, 'picture or drawing', 'pictures or drawings')} that could not become an image file"] if n else []


def bounded(said: list[str]) -> list[str]:
    """The warnings of a document, few and short."""
    said = [s if len(s) <= WARNING_CHARS else s[: WARNING_CHARS - 1] + "…" for s in said]
    return said if len(said) <= WARNINGS_MAX else [*said[: WARNINGS_MAX - 1], f"and {len(said) - WARNINGS_MAX + 1} more"]
