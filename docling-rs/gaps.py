"""What docling-rs passes over without a word, read in the document beside it:
the pages of a PDF whose object is no page, which it skips and does not
count; the values of a PDF's form; the speaker notes of a ppt; and the
deleted text of an rtf with tracked changes, which it keeps. The browser's
page finds the first two the same way (browser/gaps.js).

Each is a help: a document that cannot be read here, or not in SECONDS, is
converted all the same, and nothing is said of it. They run in the server's
own process, on files anybody may have made: what they hold is bounded, and
their loops look at the time."""

from __future__ import annotations

import logging
import mmap
import pathlib
import re
import struct
import time
import zlib
from typing import NamedTuple

log = logging.getLogger("docling-rs")

# How long each of these may look at a document.
SECONDS = 5


class TooLong(Exception):
    pass


def _deadline():
    """What a loop calls at each turn: it raises once the time is up."""
    end = time.monotonic() + SECONDS

    def check():
        if time.monotonic() > end:
            raise TooLong

    return check


# --- a PDF's objects ---

# What reading the packed objects of a PDF may come to, one stream and all of
# them: what is read and what it becomes, and as much as BROKEN for one that
# gives nothing.
PACKED_MAX, PACKED_ALL, BROKEN = 32 << 20, 128 << 20, 64 << 10
# An object longer than this, or a string in it, is no page and no field; the
# few words before a stream of objects, and the list of numbers it starts with.
OBJECT_MAX, ABOUT_MAX, HEAD_MAX = 2 << 20, 1024, 1 << 20
OBJECTS_MAX, PAGES_MAX = 1_000_000, 100_000
# How much of a field's text is looked for on the page.
VALUE_CHARS = 1000

_NUMBERS = re.compile(rb"(?<![0-9])([0-9]{1,10})[\0\t\n\f\r ]{1,4}[0-9]{1,5}[\0\t\n\f\r ]{1,4}\Z")
_ROOT = re.compile(rb"/Root[\0\t\n\f\r ]*([0-9]{1,10})[\0\t\n\f\r ]+[0-9]{1,5}[\0\t\n\f\r ]+R")
_TOKEN = re.compile(
    rb"(?:[\0\t\n\f\r ]+|%[^\r\n]*)|(<<|\[)|(>>|\])|(\()|<([0-9A-Fa-f\0\t\n\f\r ]*)>"
    rb"|/([^\0\t\n\f\r ()<>\[\]{}/%]*)|([+-]?[0-9]*\.?[0-9]+)|([A-Za-z]+)|.", re.S)
_IN_STRING = re.compile(rb"[()]|\\(?:[0-7]{1,3}|\r\n|.)", re.S)
_ESCAPES = {b"n": b"\n", b"r": b"\r", b"t": b"\t", b"b": b"\b", b"f": b"\f"}


class Ref(NamedTuple):
    number: int


def _string(data, at: int, end: int, check) -> tuple[bytes, int]:
    """A PDF string, from after its first parenthesis."""
    out, depth, start = [], 1, at
    for m in _IN_STRING.finditer(data, at, end):
        check()
        t = m.group()
        if t == b"(":
            depth += 1
        elif t == b")":
            depth -= 1
            if not depth:
                return b"".join(out) + data[start:m.start()], m.end()
        else:
            out.append(data[start:m.start()])
            e = t[1:]
            out.append(bytes([int(e, 8) & 255]) if e[:1].isdigit() and e < b"8" else b"" if e in (b"\n", b"\r", b"\r\n") else _ESCAPES.get(e, e))
            start = m.end()
    raise ValueError("a string without an end")


def _value(data, at: int, check, longest: int = OBJECT_MAX):
    """The object at a place of the file, a name as text, a string as bytes;
    and where it ends, at endobj, stream or the end."""
    stack: list[list] = [[]]
    end = min(len(data), at + longest)
    while at < end:
        check()
        m = _TOKEN.match(data, at, end)
        at = m.end()
        opens, closes, string, hexa, name, number, word = m.groups()
        top = stack[-1]
        if opens:
            stack.append([])
        elif closes:
            if len(stack) == 1:
                break
            stack.pop()
            stack[-1].append(top if closes == b"]" else dict(zip((k for k in top[::2] if isinstance(k, str)), top[1::2])))
        elif string:
            text, at = _string(data, at, end, check)
            top.append(text)
        elif hexa is not None:
            digits = b"".join(hexa.split()).replace(b"\0", b"")
            top.append(bytes.fromhex((digits + b"0" * (len(digits) % 2)).decode()))
        elif name is not None:
            top.append(re.sub(rb"#([0-9A-Fa-f]{2})", lambda h: bytes([int(h[1], 16)]), name).decode("latin-1"))
        elif number:
            top.append(int(number) if number.lstrip(b"+-").isdigit() else float(number))
        elif word == b"R" and len(top) > 1 and isinstance(top[-2], int):
            top[-2:] = [Ref(top[-2])]
        elif word in (b"endobj", b"stream", b"obj"):
            break
        elif word:
            top.append({b"true": True, b"false": False}.get(word))
    return (stack[0][0] if stack[0] else None), at


class Pdf:
    """The objects of a PDF by their numbers, the last of each: found by
    looking for them, not by its table, which a damaged file has wrong."""

    def __init__(self, data, check):
        self.data, self.check, self.at, self.known = data, check, {}, {}
        locked = data.rfind(b"/Encrypt") >= 0
        self.packed = 0
        end, room = -1, OBJECTS_MAX
        while room and (end := data.find(b"obj", end + 1)) >= 0:
            check()
            if m := _NUMBERS.search(data[max(0, end - 24) : end]):
                room -= 1
                self.at[int(m[1])] = (data, end + 3)
                if b"/ObjStm" in data[end + 3 : end + 500] and not locked and self.packed < PACKED_ALL and not self._unpack(end + 3):
                    self.packed += BROKEN

    def _unpack(self, at: int) -> bool:
        """The objects packed in a stream, as most of a new PDF's are; whether
        there were any."""
        try:
            about, start = _value(self.data, at, self.check, ABOUT_MAX)
            if about.get("Type") != "ObjStm" or about.get("Filter") not in ("FlateDecode", ["FlateDecode"]) or about.get("DecodeParms"):
                return False
            first = about["First"]
            if not 0 < first <= HEAD_MAX:
                return False
            start += 2 if self.data[start : start + 2] == b"\r\n" else 1
            text, d, most = [], zlib.decompressobj(), self.packed + PACKED_MAX
            while not d.eof and self.packed < most and (given := d.unconsumed_tail or self.data[start : start + 65536]):
                self.check()
                if not d.unconsumed_tail:
                    start += 65536
                    self.packed += len(given)
                text.append(d.decompress(given, 1 << 20))
                self.packed += len(text[-1])
            text = b"".join(text)
            head = [int(n) for n in text[:first].split()]
            for number, offset in zip(head[::2], head[1::2]):
                self.at[number] = (text, first + offset)
            return len(head) > 1
        except (ValueError, TypeError, KeyError, AttributeError, zlib.error):
            return False

    def get(self, v):
        """What a value is, a reference followed to its object."""
        for _ in range(10):
            if not isinstance(v, Ref):
                return v
            if v.number not in self.known:
                place = self.at.get(v.number)
                try:
                    self.known[v.number] = _value(*place, self.check)[0] if place else None
                except ValueError:
                    self.known[v.number] = None
            v = self.known[v.number]
        return None

    def dict(self, v) -> dict:
        v = self.get(v)
        return v if isinstance(v, dict) else {}

    def pages(self) -> list[dict | None]:
        """The pages its tree names, in order: None for one that is not in
        the file, or is something else."""
        root, end = None, len(self.data)
        while not root and (end := self.data.rfind(b"/Root", 0, end)) >= 0:
            self.check()
            root = _ROOT.match(self.data, end, end + 200)
        catalog = self.dict(Ref(int(root[1]))) if root else {}
        out: list[dict | None] = []
        seen: set[int] = set()
        todo = [catalog.get("Pages")]
        if not isinstance(self.get(todo[0]), dict):
            return []
        while todo:
            self.check()
            at = todo.pop()
            if isinstance(at, Ref):
                if at.number in seen:
                    continue
                seen.add(at.number)
            node = self.dict(at)
            kids = self.get(node.get("Kids"))
            if node.get("Type") != "Page" and isinstance(kids, list):
                todo += reversed(kids)
                if len(out) + len(todo) > PAGES_MAX:
                    return []  # too many, or a tree that goes round
            else:
                out.append(node if node.get("Type") == "Page" else None)
        return out

    def filled(self, page: dict) -> dict:
        """The fields of the form on a page with a value, by who holds it:
        its text, or None for a box or a button that is ticked."""
        out = {}
        for ref in self.get(page.get("Annots")) or []:
            self.check()
            widget = self.dict(ref)
            # Hidden, or not shown on a screen.
            if widget.get("Subtype") != "Widget" or int(self.get(widget.get("F")) or 0) & 34:
                continue
            kind, flags, value, holder, node, at = None, None, None, None, widget, ref
            for _ in range(30):
                kind = kind or self.get(node.get("FT"))
                flags = self.get(node.get("Ff")) if flags is None else flags
                if value is None and node.get("V") is not None:
                    value, holder = self.get(node["V"]), at
                at = node.get("Parent")
                node = self.dict(at)
                if not node:
                    break
            holder = holder.number if isinstance(holder, Ref) else id(widget)
            if kind == "Btn":
                state = value or widget.get("AS")
                if not int(flags or 0) & 0x10000 and isinstance(state, str) and state not in ("", "Off"):
                    out[holder] = None
            elif kind in ("Tx", "Ch"):
                texts = value[:VALUE_CHARS] if isinstance(value, list) else [value]
                said = " ".join(text_of(v[: 4 * VALUE_CHARS]) for v in texts if isinstance(v, bytes)).strip()
                if said:
                    out[holder] = said[:VALUE_CHARS]
        return out


def text_of(v: bytes) -> str:
    if v[:2] in (b"\xfe\xff", b"\xff\xfe"):
        return v.decode("utf-16", "replace")
    return v.removeprefix(b"\xef\xbb\xbf").decode("utf-8" if v[:3] == b"\xef\xbb\xbf" else "latin-1", "replace")


class PdfGaps(NamedTuple):
    # How many pages the document says it has, and which of them it lacks.
    pages: int = 0
    lost: frozenset[int] = frozenset()
    # The text of each field that has one, None for a ticked box, by page: no
    # more than its first VALUE_CHARS.
    filled: dict[int, list[str | None]] = {}


def pdf_gaps(path: pathlib.Path) -> PdfGaps:
    try:
        with open(path, "rb") as f, mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ) as data:
            pdf = Pdf(data, _deadline())
            pages = pdf.pages()
            filled, seen = {}, set()
            for n, page in enumerate(pages, 1):
                on = pdf.filled(page) if page and page.get("Annots") else {}
                values = [v for k, v in on.items() if k not in seen]
                seen |= on.keys()
                if values:
                    filled[n] = values
            return PdfGaps(len(pages), frozenset(n for n, page in enumerate(pages, 1) if page is None), filled)
    except Exception as e:
        log.warning("the form and the pages of a PDF could not be looked at: %s", type(e).__name__)
        return PdfGaps()


def renumbered(doc, gaps: PdfGaps, count: int | None) -> int | None:
    """Gives the pages of a document back the numbers they have in its file,
    which docling-rs counts without the ones it lacks; and how many the file
    says it has. count is docling-rs's."""
    if not gaps.lost or count != gaps.pages - len(gaps.lost):
        return count
    there = dict(enumerate((n for n in range(1, gaps.pages + 1) if n not in gaps.lost), 1))
    pages = {}
    for n, page in doc.pages.items():
        page.page_no = there.get(n, n)
        pages[page.page_no] = page
    doc.pages = pages
    for item in (*doc.texts, *doc.tables, *doc.pictures, *doc.key_value_items, *doc.form_items):
        for p in item.prov:
            p.page_no = there.get(p.page_no, p.page_no)
    return gaps.pages


def _bare(s: str) -> str:
    return "".join(s.split()).casefold()


def unread_fields(doc, gaps: PdfGaps, first: int) -> list[str]:
    """What to say of the values of the form on the first pages, when some
    are not in the document's text: docling-rs reads what a page prints, and
    a form that was printed flat has them there."""
    values = [v for n, vs in gaps.filled.items() if n <= first for v in vs]
    if not values:
        return []
    text, check = _bare(" ".join([*(t.text for t in doc.texts), *(c.text for t in doc.tables for c in t.data.table_cells)])), _deadline()
    try:
        for v in set(values):
            check()
            if v is None or _bare(v) not in text:
                break
        else:
            return []
    except TooLong:
        return []
    return [f"left out: the {'value of a form field' if len(values) == 1 else f'values of {len(values)} form fields'}, which docling-rs does not read in a pdf"]


# --- a ppt's speaker notes ---

_END = 0xFFFFFFFA  # and what is above it: no sector


def _streams(data, check) -> dict[str, bytes]:
    """The streams of an old Office document that a ppt keeps its text in."""
    if data[:8] != b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1":
        return {}
    size, small = 1 << struct.unpack_from("<H", data, 30)[0], 1 << struct.unpack_from("<H", data, 32)[0]
    folder, _, cutoff, small_fat, _, more, _ = struct.unpack_from("<7I", data, 48)
    if size not in (512, 4096):
        return {}

    def sector(n: int) -> bytes:
        return data[(n + 1) * size : (n + 2) * size]

    def chain(start: int, table, read, limit: int) -> bytes:
        out = []
        while start < _END and start < len(table) and len(out) < limit:
            check()
            out.append(read(start))
            start = table[start]
        return b"".join(out)

    # The table has a number for each sector, however often a file names it.
    count = len(data) // size
    where = list(struct.unpack_from("<109I", data, 76))
    while more < _END and len(where) < count // (size // 4) + 110:
        check()
        s = struct.unpack(f"<{size // 4}I", sector(more))
        where += s[:-1]
        more = s[-1]
    fat: list[int] = []
    for w in where:
        check()
        if w < count and len(fat) < count:
            s = sector(w)
            fat += struct.unpack(f"<{len(s) // 4}I", s)
    entries = chain(folder, fat, sector, count)
    found = {}
    for at in range(0, len(entries) - 127, 128):
        check()
        chars, kind = struct.unpack_from("<HB", entries, at + 64)
        name = entries[at : at + max(0, min(chars, 64) - 2)].decode("utf-16-le", "replace")
        found[name if kind == 2 else "/" if kind == 5 else ""] = struct.unpack_from("<II", entries, at + 116)
    little = chain(found.get("/", (_END, 0))[0], fat, sector, count)
    table = memoryview(chain(small_fat, fat, sector, count)).cast("I")
    out = {}
    for name in ("Current User", "PowerPoint Document"):
        start, length = found.get(name, (_END, 0))
        length = min(length, len(data))
        if length < cutoff:
            whole = chain(start, table, lambda n: little[n * small : (n + 1) * small], length // small + 1)
        else:
            whole = chain(start, fat, sector, length // size + 1)
        out[name] = whole[:length]
    return out


def _records(data: bytes, at: int, end: int, check):
    while at + 8 <= end:
        check()
        about, kind, length = struct.unpack_from("<HHI", data, at)
        yield about & 15 == 15, kind, at + 8, min(at + 8 + length, end)
        at += 8 + length


def _notes_text(data: bytes, at: int, end: int, check, depth: int = 0) -> bool:
    """Whether the notes' own box of a page of notes holds a text: not its
    header, its date, its number."""
    for holds, kind, a, b in _records(data, at, end, check):
        if not holds or depth > 20:
            continue
        if kind != 0xF004:  # a shape
            if _notes_text(data, a, b, check, depth + 1):
                return True
            continue
        place, text = None, False
        todo = [(a, b)]
        while todo:
            for inner, k, x, y in _records(data, *todo.pop(), check):
                if inner or k == 0xF00D:  # the shape's text comes as a container without its mark
                    todo.append((x, y))
                elif k == 0x0BC3 and y - x >= 5:
                    place = data[x + 4]
                elif k == 0x0FA0:
                    text |= bool(data[x:y].decode("utf-16-le", "replace").strip())
                elif k == 0x0FA8:
                    text |= bool(data[x:y].decode("latin-1").strip())
        if text and place == 12:
            return True
    return False


def ppt_notes(path: pathlib.Path) -> int:
    """How many slides of a ppt have speaker notes."""
    try:
        check = _deadline()
        with open(path, "rb") as f, mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ) as file:
            streams = _streams(file, check)
        if not streams:
            return 0  # a pptx under an old name
        data, user = streams.get("PowerPoint Document", b""), streams.get("Current User", b"")
        live: dict[int, int] = {}
        edit = struct.unpack_from("<I", user, 16)[0]
        for _ in range(1000):
            # A presentation saved again and again holds what it was before:
            # the last place of each object is where it is.
            before, table = struct.unpack_from("<II", data, edit + 16)
            at, end = table + 8, table + 8 + struct.unpack_from("<I", data, table + 4)[0]
            while at < end:
                check()
                head = struct.unpack_from("<I", data, at)[0]
                first, n = head & 0xFFFFF, head >> 20
                for i, place in enumerate(struct.unpack_from(f"<{n}I", data, at + 4)):
                    live.setdefault(first + i, place)
                at += 4 + 4 * n
            if not before or before >= edit:
                break
            edit = before
        found = 0
        for place in set(live.values()):  # many numbers may share one
            check()
            _, kind, length = struct.unpack_from("<HHI", data, place)
            found += kind == 0x03F0 and _notes_text(data, place + 8, min(place + 8 + length, len(data)), check)
        return found
    except (OSError, struct.error, ValueError, TypeError, TooLong) as e:
        log.warning("the speaker notes of a ppt could not be counted: %s", type(e).__name__)
        return 0


def unread_ppt_notes(path: pathlib.Path) -> list[str]:
    n = ppt_notes(path)
    return [f"left out: the speaker notes of {n} {'slide' if n == 1 else 'slides'}, which docling-rs does not read in a ppt"] if n else []


# --- an rtf's deleted text ---

_RTF = re.compile(rb"\\bin(-?[0-9]{1,10}) ?|\\'[0-9A-Fa-f]{0,2}|\\([A-Za-z]+)(-?[0-9]{1,10})? ?|\\.|([{}])|[^\\{}]+", re.S)
_DELETED = re.compile(rb"\\deleted(?![A-Za-z0])")
# The next deletion, and what is not one before it: raw bytes, a backslash.
_NEXT = re.compile(rb"\\(?:(deleted)(?![A-Za-z0])|bin([0-9]{1,10}) ?|\\)")
# What a deletion takes away with all it holds, and what of it goes besides
# the text: the ends of paragraphs, cells and rows stay, as in a doc.
_WHOLE = re.compile(rb"\{\s*(?:\\\*\s*)?\\(?:pict|shppict|nonshppict|shp|object|field|footnote)(?![A-Za-z])")
_AS_TEXT = {b"u", b"tab", b"line", b"emdash", b"endash", b"bullet", b"lquote", b"rquote", b"ldblquote", b"rdblquote", b"emspace", b"enspace", b"qmspace"}


def accepted_rtf(path: pathlib.Path, folder: str) -> tuple[pathlib.Path, list[str]]:
    """A copy of an rtf without the text its tracked changes deleted, itself
    when it has none; and what to say of it. One that takes too long is given
    as it is: half a copy may have lost the end of a group, and the text
    after it."""
    with open(path, "rb") as f, mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ) as data:
        if not _DELETED.search(data):
            return path, []
        check = _deadline()
        out: list[bytes] = []
        kept = at = 0
        try:
            while m := _NEXT.search(data, at):
                check()
                at = m.end()
                if m[2]:
                    at = min(len(data), at + int(m[2]))
                elif m[1]:
                    out.append(data[kept : m.start()])
                    kept = at = _deletion(data, m.start(), out, check)
        except TooLong:
            log.warning("the tracked changes of an rtf took too long to read")
            return path, ["the tracked changes took too long to read: text they deleted may be here"]
        out.append(data[kept:])
        to = pathlib.Path(folder) / "accepted.rtf"
        to.write_bytes(b"".join(out))
        return to, []


def _deletion(data, at: int, out: list[bytes], check) -> int:
    """Puts in out what stays of a deletion, from its \\deleted to where
    nothing is deleted any more, and says where that is."""
    deleted, before = False, []
    whole = 0  # how many groups were open where one that goes began
    while at < len(data):
        check()
        m = _RTF.match(data, at)
        if m is None:
            break
        start, at = at, m.end()
        raw, word, number, brace = m.groups()
        if raw is not None:
            at = min(len(data), at + max(0, int(raw)))
        gone = deleted or whole
        if brace == b"{":
            if deleted and not whole and _WHOLE.match(data, start):
                whole = len(before) + 1
            before.append(deleted)
            gone = whole
        elif brace == b"}":
            deleted = before.pop() if before else False
            gone = whole
            if whole and len(before) < whole:
                whole = 0
        elif word:
            if word == b"deleted":
                deleted = number is None or int(number) != 0
            elif word == b"plain":
                deleted = False
            gone = whole or gone and word in _AS_TEXT
        elif m[0][:1] == b"\\" and m[0][1:2] in b"*\r\n":
            gone = whole
        if not gone:
            out.append(data[start:at])
        if not deleted and not before:
            break
    return at
