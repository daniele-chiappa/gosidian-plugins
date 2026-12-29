"""Tests of what the plugin does beside docling-rs (gaps.py):
python -m unittest test_gaps (scripts/test.sh runs them)."""

import os
import pathlib
import struct
import sys
import tempfile
import time
import unittest
import zlib
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import gaps  # noqa: E402


class File(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.folder = d.name

    def file(self, name: str, data: bytes) -> pathlib.Path:
        path = pathlib.Path(self.folder) / name
        path.write_bytes(data)
        return path

    def soon(self, look, name: str, data: bytes):
        """What look gives of a file made to keep it busy, with half a second
        to look: it stops by then, but for what one step takes."""
        path, before = self.file(name, data), time.monotonic()
        with mock.patch.object(gaps, "SECONDS", 0.5), self.assertLogs("docling-rs") as logs:
            gaps.log.warning("-")
            got = look(path)
        self.assertLess(time.monotonic() - before, 5, name)
        return got, len(logs.output) > 1


def pdf(*objects, packed=(), root=1) -> bytes:
    """A PDF of (number, body) objects, without the table a reader would
    want; those of packed go in a stream of objects, as most programs do."""
    out = b"%PDF-1.7\n" + b"".join(b"%d 0 obj\n%s\nendobj\n" % o for o in objects)
    if packed:
        bodies = b" ".join(b for _, b in packed)
        at = [sum(len(b) + 1 for _, b in packed[:i]) for i in range(len(packed))]
        head = b" ".join(b"%d %d" % (n, a) for (n, _), a in zip(packed, at)) + b" "
        data = zlib.compress(head + bodies)
        out += b"900 0 obj\n<</Type /ObjStm /N %d /First %d /Filter /FlateDecode /Length %d>>\nstream\n%s\nendstream\nendobj\n" % (len(packed), len(head), len(data), data)
    return out + b"trailer\n<</Root %d 0 R>>\n%%%%EOF" % root


CATALOG = (1, b"<</Type /Catalog /Pages 2 0 R>>")
PAGE = b"<</Type /Page /Parent 2 0 R>>"


class PagesOfAPdf(File):
    def pages(self, *objects, **kw):
        g = gaps.pdf_gaps(self.file("hedge.pdf", pdf(CATALOG, *objects, **kw)))
        return g.pages, sorted(g.lost)

    def test_a_page_that_is_none(self):
        tree = (2, b"<</Type /Pages /Count 4 /Kids [3 0 R 4 0 R 5 0 R 6 0 R]>>")
        self.assertEqual(self.pages(tree, *((n, PAGE) for n in (3, 4, 5, 6))), (4, []))
        # One is not in the file, one is something else.
        self.assertEqual(self.pages(tree, (3, PAGE), (5, b"<</Type /Catalog>>"), (6, PAGE)), (4, [2, 3]))

    def test_a_tree_of_trees_packed_and_saved_again(self):
        packed = ((2, b"<</Type/Pages/Kids[3 0 R 6 0 R]>>"), (3, b"<</Type/Pages/Kids[4 0 R 5 0 R]>>"), (4, PAGE), (5, b"null"), (6, PAGE))
        self.assertEqual(self.pages(packed=packed), (3, [2]))
        data = pdf(CATALOG, packed=packed) + b"\n5 0 obj\n" + PAGE + b"\nendobj\n"
        self.assertEqual(gaps.pdf_gaps(self.file("again.pdf", data)).lost, frozenset())

    def test_a_tree_that_goes_round(self):
        self.assertEqual(self.pages((2, b"<</Type /Pages /Kids [3 0 R 2 0 R]>>"), (3, PAGE)), (1, []))

    def test_what_is_no_pdf(self):
        for data in (b"", b"not a PDF", b"1 0 obj <</Pages (never ends", b"/Root 1 0 R 1 0 obj <</Pages 2 0 R>> 2 0 obj ((((", b"/Root 1 0 R"):
            self.assertEqual(gaps.pdf_gaps(self.file("odd.pdf", data)), gaps.PdfGaps())


class ABusyPdf(File):
    """Small files whose reading grows with the square of their size, or never
    ends: nothing is said of them."""

    def test_strings_and_arrays_that_do_not_end(self):
        for each in (rb"1 0 obj (/ObjStm \a", b"1 0 obj [ /ObjStm ", b"1 0 obj%/ObjStm ", b"/Root 1 0 R ", b"/Root 1 0 X "):
            got, _ = self.soon(gaps.pdf_gaps, "odd.pdf", b"%PDF-1.7\n" + (each + b"\n") * 50_000)
            self.assertEqual(got, gaps.PdfGaps())

    def test_a_string_longer_than_an_object(self):
        pages = (2, b"<</Type /Pages /Kids [3 0 R 4 0 R]>>")
        data = pdf(CATALOG, pages, (3, PAGE), (4, b"<</Type /Page /X (" + b"x" * gaps.OBJECT_MAX + b")>>"))
        self.assertEqual(gaps.pdf_gaps(self.file("long.pdf", data)), gaps.PdfGaps(2, frozenset({2})))

    def test_streams_of_objects_that_are_none(self):
        # They give nothing, or break at the end: each is read up to there.
        stored = b"\x78\x01" + b"\0\0\0\xff\xff" * 400_000
        for body in (stored, zlib.compress(bytes(30 << 20))[:-9] + b"\xff" * 9):
            one = b"1 0 obj <</Type /ObjStm /First 4 /Filter /FlateDecode>>stream\n"
            got, _ = self.soon(gaps.pdf_gaps, "odd.pdf", one * 2000 + body)
            self.assertEqual(got, gaps.PdfGaps())

    def test_objects_that_hold_one_another(self):
        n = 3000
        refs = b" ".join(b"%d 0 R" % i for i in range(10, 10 + n))
        inside = b"".join(b"%d 0 obj%%" % i for i in range(10, 10 + n))
        got, late = self.soon(gaps.pdf_gaps, "odd.pdf", pdf(CATALOG, (2, b"<</Type /Pages /Kids [" + refs + b"]>>")) + inside + b"\n" + b"1 " * 500_000)
        self.assertEqual((got, late), (gaps.PdfGaps(), True))

    def test_a_tree_that_grows(self):
        kids = (3, b"[<</Kids 3 0 R>> " + b"1 " * 50_000 + b"]")
        got, _ = self.soon(gaps.pdf_gaps, "odd.pdf", pdf(CATALOG, (2, b"<</Type /Pages /Kids 3 0 R>>"), kids))
        self.assertEqual(got, gaps.PdfGaps())
        got, late = self.soon(gaps.pdf_gaps, "odd.pdf", pdf(CATALOG, (2, b"<</Type /Pages /Kids 3 0 R>>"), (3, b"[<</Kids 3 0 R>>]")))
        self.assertEqual((got, late), (gaps.PdfGaps(), True))

    def test_the_same_fields_on_every_page(self):
        n = 5000
        pages = (2, b"<</Type /Pages /Kids [" + b"3 0 R 5 0 R " + b"<</Type /Page /Annots 4 0 R>> " * n + b"]>>")
        fields = (4, b"[" + b"<</Subtype /Widget /FT /Tx /V 6 0 R>> " * n + b"]")
        got, late = self.soon(gaps.pdf_gaps, "odd.pdf", pdf(CATALOG, pages, (3, PAGE), fields, (5, PAGE), (6, b"(" + b"x" * 1_000_000 + b")")))
        self.assertEqual((got, late), (gaps.PdfGaps(), True))

    def test_a_long_value_is_cut(self):
        data = pdf(CATALOG, (2, b"<</Type /Pages /Kids [3 0 R]>>"), (3, b"<</Type /Page /Annots [4 0 R]>>"), (4, b"<</Subtype /Widget /FT /Tx /V (" + b"rose " * 9000 + b")>>"))
        self.assertEqual(gaps.pdf_gaps(self.file("form.pdf", data)).filled, {1: ["rose " * 200]})


class FormOfAPdf(File):
    def filled(self, *fields: bytes, more=()):
        """The fields on the first of two pages, the last of them on both."""
        refs = [b"%d 0 R" % n for n in range(10, 10 + len(fields))]
        return gaps.pdf_gaps(self.file("form.pdf", pdf(
            CATALOG, (2, b"<</Type /Pages /Kids [3 0 R 4 0 R]>>"),
            (3, b"<</Type /Page /Annots [%s]>>" % b" ".join(refs)), (4, b"<</Type /Page /Annots 5 0 R>>"), (5, b"[%s]" % refs[-1]),
            *((n, b"<</Subtype /Widget " + f + b">>") for n, f in enumerate(fields, 10)), *more))).filled

    def test_the_values(self):
        self.assertEqual(self.filled(
            rb"/FT /Tx /V (Marigold \(M\) Qu\351nce)", b"/FT /Tx /V <FEFF0041>", b"/FT /Ch /V [(red) (blue)]", b"/FT /Btn /V /Yes", b"/FT /Btn /AS /On"),
            {1: ["Marigold (M) Qu\xe9nce", "A", "red blue", None, None]})

    def test_what_is_no_value(self):
        self.assertEqual(self.filled(
            b"/FT /Tx", b"/FT /Tx /V ( )", b"/FT /Btn /V /Off", b"/FT /Btn /Ff 65536 /V /Yes", b"/FT /Sig /V 9 0 R", b"/FT /Tx /F 2 /V (hidden)",
            b"/FT /Tx /F 32 /V (not shown)"), {})

    def test_a_field_of_several_boxes_counts_once(self):
        self.assertEqual(self.filled(b"/Parent 20 0 R", b"/Parent 20 0 R /F 4", more=((20, b"<</FT /Tx /V (9 Larkspur Lane) /Kids [10 0 R 11 0 R]>>"),)),
                         {1: ["9 Larkspur Lane"]})


def record(kind: int, body: bytes, holds=False) -> bytes:
    return struct.pack("<HHI", 15 if holds else 0, kind, len(body)) + body


def box(text: str, place: int) -> bytes:
    """A shape of a page of notes with its text."""
    return record(0xF004, record(0xF011, record(0x0BC3, struct.pack("<iBBH", 0, place, 0, 0)), True)
                  + record(0xF00D, record(0x0FA0, text.encode("utf-16-le"))), True)


def notes(text: str) -> bytes:
    return record(0x03F0, record(0x040C, record(0xF002, box("7", 8) + box(text, 12), True), True), True)


def ppt(*saved: dict[int, bytes], places=()) -> bytes:
    """A presentation saved once for each dict of objects, by their number:
    its text in one stream, long enough for sectors of its own, the current
    edit in a small one. places are those of more objects, whatever is there."""
    data, before = b"", 0
    for objects in saved:
        at = {}
        for n, body in objects.items():
            at[n] = len(data)
            data += body
        at |= dict(enumerate(places, 1000))
        table = len(data)
        data += record(0x1772, b"".join(struct.pack("<II", 1 << 20 | n, a) for n, a in at.items()))
        edit = len(data)
        data += record(0x0FF5, struct.pack("<IIII", 0, 0, before, table) + bytes(12))
        before = edit
    data = data.ljust(max(8192, -(-len(data) // 512) * 512), b"\0")
    user = record(0x0FF6, struct.pack("<III", 20, 0xE391C05F, before)).ljust(64, b"\0")
    entry = lambda name, kind, start, size: name.encode("utf-16-le").ljust(64, b"\0") + struct.pack("<HBB", 2 * len(name) + 2, kind, 1) + bytes(48) + struct.pack("<IQ", start, size)
    n, end = len(data) // 512, 0xFFFFFFFE
    # Sectors: the text, the folder, the small table, the small streams, the table.
    fat = [*range(1, n), end, end, end, end]
    tables = (len(fat) + 127) // 128
    while tables < (len(fat) + tables + 127) // 128:
        tables += 1
    fat += [0xFFFFFFFD] * tables
    head = b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1".ljust(24, b"\0") + struct.pack("<HHHHH", 0x3E, 3, 0xFFFE, 9, 6) + bytes(10)
    head += struct.pack("<8I", tables, n, 0, 4096, n + 1, 1, end, 0) + struct.pack("<109I", *range(n + 3, n + 3 + tables), *[0xFFFFFFFF] * (109 - tables))
    folder = entry("Root Entry", 5, n + 2, 64) + entry("Current User", 2, 0, 28) + entry("PowerPoint Document", 2, 0, len(data)) + bytes(128)
    return head + data + folder + struct.pack("<I", end).ljust(512, b"\xff") + user.ljust(512, b"\0") + struct.pack(f"<{len(fat)}I", *fat).ljust(512 * tables, b"\xff")


class NotesOfAPpt(File):
    def count(self, *saved) -> int:
        return gaps.ppt_notes(self.file("beds.ppt", ppt(*saved)))

    def test_the_slides_with_notes(self):
        self.assertEqual(self.count({1: notes("Thank the volunteers"), 2: notes(" "), 3: record(0x03EE, b"", True), 4: notes("Say hello")}), 2)

    def test_a_note_taken_away_later(self):
        self.assertEqual(self.count({1: notes("Thank the volunteers"), 2: notes("Say hello")}, {2: notes("")}), 1)

    def test_what_is_said(self):
        self.assertEqual(gaps.unread_ppt_notes(self.file("beds.ppt", ppt({1: notes("Thank the volunteers")}))),
                         ["left out: the speaker notes of 1 slide, which docling-rs does not read in a ppt"])

    def test_what_is_no_ppt(self):
        whole = ppt({1: notes("Thank the volunteers")})
        for data in (b"", b"PK a pptx", whole[:700], whole[:2600]):
            self.assertEqual(gaps.unread_ppt_notes(self.file("odd.ppt", data)), [])


class ABusyPpt(File):
    def test_many_objects_at_one_place(self):
        page = record(0x03F0, record(0, b"") * 20_000, True)
        got, late = self.soon(gaps.ppt_notes, "beds.ppt", ppt({1: notes("Say hello"), 2: page}, places=[len(notes("Say hello"))] * 20_000))
        self.assertEqual((got, late), (1, False))

    def test_objects_that_hold_one_another(self):
        # Each is a page of notes whose records are those of all that follow.
        n = 20_000
        body = (struct.pack("<HHI", 15, 0x03F0, 1 << 30) + struct.pack("<HHI", 0, 0, 8)) * n
        got, late = self.soon(gaps.unread_ppt_notes, "beds.ppt", ppt({1: body}, places=range(0, 16 * n, 16)))
        self.assertEqual((got, late), ([], True))

    def test_sectors_that_go_round(self):
        whole = ppt({1: notes("Thank the volunteers")})
        # The list of the table's sectors goes on in one that names the first again and again, and itself.
        ring = len(whole) // 512 - 1
        first = struct.unpack_from("<I", whole, 76)[0]
        data = whole[:68] + struct.pack("<II", ring, 1) + whole[76:] + struct.pack("<128I", *[first] * 127, ring) + bytes(8 << 20)
        self.assertEqual(self.soon(gaps.ppt_notes, "beds.ppt", data), (1, False))
        # The text's sectors: the last goes back to the first.
        at = 512 * (first + 1)
        n = struct.unpack_from("<I", whole, 48)[0]
        data = whole[: at + 4 * (n - 1)] + bytes(4) + whole[at + 4 * n :]
        self.assertEqual(self.soon(gaps.ppt_notes, "beds.ppt", data), (1, False))


class DeletedText(File):
    def accepted(self, body: bytes) -> bytes:
        path = self.file("hedge.rtf", rb"{\rtf1\ansi " + body + b"}")
        return gaps.accepted_rtf(path, self.folder)[0].read_bytes().removeprefix(rb"{\rtf1\ansi ").removesuffix(b"}")

    def test_what_was_deleted_goes(self):
        self.assertEqual(self.accepted(rb"Cut in {\deleted\revauthdel1 April}{\revised March}.\par"),
                         rb"Cut in {\deleted\revauthdel1 }{\revised March}.\par")
        # Its letters by their codes, its tabs; the braces and the bars of a text are not groups.
        self.assertEqual(self.accepted(rb"{\deleted caff\'e8\tab \u8364 ?\{\}\~\\}Yes \{no\}"), rb"{\deleted }Yes \{no\}")

    def test_the_ends_of_paragraphs_and_cells_stay(self):
        self.assertEqual(self.accepted(rb"{\deleted A\cell B\par}\row"), rb"{\deleted \cell \par}\row")

    def test_where_a_deletion_ends(self):
        self.assertEqual(self.accepted(rb"\deleted a{\b b}\deleted0 c"), rb"\deleted {\b }\deleted0 c")
        self.assertEqual(self.accepted(rb"{\deleted a\plain b}c"), rb"{\deleted \plain b}c")

    def test_a_deleted_picture_and_note_go_whole(self):
        self.assertEqual(self.accepted(rb"{\deleted a{\*\shppict{\pict\pngblip 00ff}}{\footnote Never in {\b a} frost.} b}c"), rb"{\deleted }c")
        self.assertEqual(self.accepted(rb"{\deleted {\pict\bin4 }}{{}}{\pict\bin3 {{{}d"), rb"{\deleted }{\pict\bin3 {{{}d")

    def test_without_changes_it_is_itself(self):
        path = self.file("hedge.rtf", rb"{\rtf1 Cut\deleted0 in March}")
        self.assertEqual(gaps.accepted_rtf(path, self.folder), (path, []))

    def test_changes_that_take_too_long(self):
        """The file goes as it is, and it is said."""
        for body in (rb"\deleted " + b"{" * 2_000_000, rb"\deleted " + rb"\bin1 a" * 1_000_000, rb"{\deleted a}" * 1_000_000, rb"{\deleted a}" + rb"\\" * 4_000_000):
            data = rb"{\rtf1 " + body
            (path, said), late = self.soon(lambda p: gaps.accepted_rtf(p, self.folder), "odd.rtf", data)
            self.assertEqual((path.name, said, late), ("odd.rtf", ["the tracked changes took too long to read: text they deleted may be here"], True))

    def test_numbers_that_are_none(self):
        self.assertEqual(self.accepted(rb"{\deleted a\bin" + b"9" * 5000 + rb"}"), rb"{\deleted ")
        self.assertEqual(self.accepted(rb"{\deleted a\b" + b"9" * 5000 + rb"}b"), rb"{\deleted \b9999999999}b")
