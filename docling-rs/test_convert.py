"""Tests of the plugin around docling-rs, with a binary made here that
answers as docling-rs does: python -m unittest test_convert (scripts/test.sh
runs them). The fake writes a DoclingDocument the test built with
docling-core, so they need the server's packages, not the image's binary
and models."""

import asyncio
import base64
import io
import json
import os
import pathlib
import stat
import sys
import tempfile
import time
import unittest
import unittest.mock as mock
import zipfile
from types import SimpleNamespace

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
WORK = tempfile.mkdtemp(prefix="docling-rs-test-")
FAKE = os.path.join(WORK, "docling-rs")
DOC_JSON = os.path.join(WORK, "document.json")
ARGV = os.path.join(WORK, "argv.json")
GIVEN = os.path.join(WORK, "given")
MODE = os.path.join(WORK, "mode")
PID = os.path.join(WORK, "pid")

# The stand-in: --version, or a conversion that copies the prepared JSON to
# --output-file and leaves its arguments for the test to read. The file
# `mode` makes it fail, or write something that is no document.
with open(FAKE, "w", encoding="utf-8") as f:
    f.write(f"""#!{sys.executable}
import json, shutil, sys
args = sys.argv[1:]
if args == ["--version"]:
    print("docling-rs 9.9.9 (chunking, mcp); ONNX Runtime 1.31")
    sys.exit(0)
json.dump(args, open({ARGV!r}, "w"))
shutil.copy(args[-1], {GIVEN!r})
mode = open({MODE!r}).read().strip()
if mode == "fail":
    sys.stderr.write("error: the file is not a PDF\\n")
    sys.exit(2)
out = args[args.index("--output-file") + 1]
if mode == "slow":
    import os, time
    open({PID!r}, "w").write(str(os.getpid()))
    time.sleep(60)
if mode == "locked":
    sys.stderr.write(f"start: {{args[-1]}} (3 pages)\\nerror: {{args[-1]}}: pdf: the PDF is encrypted: a password is required\\n")
    sys.exit(1)
if mode == "killed":
    import os
    sys.stderr.write(f"start: {{args[-1]}}\\n")
    sys.stderr.flush()
    os.kill(os.getpid(), 9)
if mode.startswith("pages "):
    sys.stderr.write(f"start: {{args[-1]}} ({{mode[6:]}} pages)\\n")
if mode == "long":
    import os, time
    open({PID!r}, "w").write(str(os.getpid()))
    sys.stderr.write(f"start: {{args[-1]}} (300 pages)\\n")
    sys.stderr.flush()
    time.sleep(60)
if mode == "garbage":
    open(out, "w").write("{{}}")
else:
    shutil.copy({DOC_JSON!r}, out)
""")
os.chmod(FAKE, os.stat(FAKE).st_mode | stat.S_IXUSR)
os.environ["DOCLING_RS_BIN"] = FAKE

sys.path.insert(0, HERE)
import documents  # noqa: E402
import server  # noqa: E402
from test_documents import NOTES, boxes, kind_of_main, with_macros  # noqa: E402
from test_gaps import CATALOG, PAGE, notes, pdf, ppt  # noqa: E402

from docling_core.types.doc import (  # noqa: E402
    BoundingBox,
    ContentLayer,
    DocItemLabel,
    DoclingDocument,
    Formatting,
    GroupLabel,
    ImageRef,
    PictureMeta,
    ProvenanceItem,
    Size,
    TableCell,
    TableData,
    TabularChartMetaField,
)


def prov(page, l, t, r, b, n=1):
    return ProvenanceItem(page_no=page, bbox=BoundingBox(l=l, t=t, r=r, b=b), charspan=(0, n))


def picture(color="red", mode="RGB"):
    return ImageRef.from_pil(Image.new(mode, (60, 40), color), dpi=72)


def page_document() -> DoclingDocument:
    """A page as docling.rs lays it out: a heading, a paragraph, a picture
    with four labels inside it, a table."""
    doc = DoclingDocument(name="page")
    doc.add_page(page_no=1, size=Size(width=600, height=800))
    doc.add_heading("Pruning the hedge", prov=prov(1, 50, 50, 300, 70))
    doc.add_text(DocItemLabel.TEXT, "Cut after the first frost.", prov=prov(1, 50, 80, 400, 95))
    pic = doc.add_picture(image=picture(), prov=prov(1, 50, 120, 400, 400))
    for k, word in enumerate(("Top shoot", "Side branch", "Old wood", "Root collar")):
        doc.add_text(DocItemLabel.TEXT, word, parent=pic, prov=prov(1, 60, 140 + 40 * k, 200, 155 + 40 * k))
    cells = [TableCell(text=t, start_row_offset_idx=r, end_row_offset_idx=r + 1, start_col_offset_idx=c, end_col_offset_idx=c + 1,
                       column_header=(r == 0))
             for r, row in enumerate((("Month", "Job"), ("March", "Feed"))) for c, t in enumerate(row)]
    doc.add_table(TableData(num_rows=2, num_cols=2, table_cells=cells), prov=prov(1, 50, 420, 400, 480))
    return doc


def prepare(doc: DoclingDocument, mode="ok", version=None):
    data = json.loads(doc.model_dump_json())
    if version:
        data["version"] = version
    with open(DOC_JSON, "w", encoding="utf-8") as f:
        json.dump(data, f)
    with open(MODE, "w") as f:
        f.write(mode)


def convert(name, doc=None, mode="ok", version=None, **kw):
    if doc is not None:
        prepare(doc, mode, version)
    with tempfile.TemporaryDirectory() as tmp:
        path = pathlib.Path(tmp) / name
        path.write_bytes(kw.pop("data", b"%PDF-1.4 not read by the fake"))
        args = dict(ocr=True, pictures=True, max_pages=200, scale=2.0, into=tmp, slides=None, picture_text=True)
        args.update(kw)
        return server.convert_sync(name, path, **args)


def argv():
    with open(ARGV) as f:
        return json.load(f)


class Page(unittest.TestCase):
    def test_markdown_pictures_and_counts(self):
        result, files = convert("hedge.pdf", page_document())
        md = result["markdown"]
        self.assertIn("## Pruning the hedge", md)
        self.assertIn("![](fig-1.png)", md)
        self.assertEqual([n for n, _ in files], ["fig-1.png"])
        self.assertEqual(Image.open(io.BytesIO(files[0][1])).size, (60, 40))
        self.assertEqual((result["pages"], result["tables"], result["title"]), (1, 1, "Pruning the hedge"))
        self.assertEqual(result["pictures"], [{"name": "fig-1.png", "page": 1, "caption": ""}])
        self.assertEqual(result["engine"], "docling-rs 9.9.9")
        self.assertIn("| Month", md)

    def test_tabs_before_a_bold_text_make_no_code_block(self):
        doc = DoclingDocument(name="letter")
        bold = Formatting(bold=True)
        doc.add_text(DocItemLabel.TEXT, "The hedge is cut.")
        doc.add_text(DocItemLabel.TEXT, "\t\tThe head gardener", formatting=bold)
        line = doc.add_inline_group()
        doc.add_text(DocItemLabel.TEXT, "\tSigned", parent=line, formatting=bold)
        doc.add_text(DocItemLabel.TEXT, " in the greenhouse", parent=line)
        doc.add_code("    prune(hedge)")
        md = convert("letter.doc", doc)[0]["markdown"]
        self.assertTrue(md.startswith("The hedge is cut.\n\n**The head gardener**\n\n**Signed** in the greenhouse\n\n"), md)
        self.assertIn("\n    prune(hedge)\n", md)

    def test_the_text_inside_a_picture_comes_under_it(self):
        md = convert("hedge.pdf", page_document())[0]["markdown"]
        at = md.index("fig-1.png")
        for word in ("Top shoot", "Side branch", "Old wood", "Root collar"):
            self.assertGreater(md.index(word), at, word)
        self.assertLess(md.index("Root collar"), md.index("| Month"))
        without = convert("hedge.pdf", page_document(), picture_text=False)[0]["markdown"]
        self.assertNotIn("Side branch", without)
        # An office document's pictures are not pages laid out: nothing under them.
        self.assertNotIn("Side branch", convert("hedge.docx", page_document())[0]["markdown"])

    def test_what_docling_rs_is_asked(self):
        convert("hedge.pdf", page_document(), ocr=False, max_pages=7, scale=1.5)
        got = argv()
        self.assertEqual(got[:4], ["--to", "json", "--images", "embedded"])
        self.assertIn("--no-ocr", got)
        self.assertEqual(got[got.index("--pages") + 1], "1-7")
        self.assertEqual(got[got.index("--images-scale") + 1], "1.5")
        self.assertTrue(got[-1].endswith("/hedge.pdf"))
        convert("hedge.docx", page_document())
        got = argv()
        self.assertNotIn("--no-ocr", got)
        self.assertNotIn("--pages", got)  # only a PDF is cut to its first pages

    def test_an_office_document_under_another_kinds_name(self):
        # docling-rs goes by the name, and finds nothing in a workbook that
        # calls itself a Word document.
        def office(folder):
            buf = io.BytesIO()
            with zipfile.ZipFile(buf, "w") as z:
                z.writestr("[Content_Types].xml", "<Types/>")
                z.writestr(folder + "part.xml", "<x/>")
            return buf.getvalue()

        for name, folder, want in (("prices.docx", "xl/", "document.xlsx"), ("deck.xlsx", "ppt/", "document.pptx"),
                                   ("prices.xlsx", "xl/", "prices.xlsx"), ("odd.docx", "other/", "odd.docx")):
            convert(name, page_document(), data=office(folder))
            self.assertEqual(os.path.basename(argv()[-1]), want, name)

    def test_a_long_name(self):
        name = "è" * 125 + "a.pdf"  # 255 bytes, the most a file's name holds
        self.assertIn("Pruning the hedge", convert(name, page_document())[0]["markdown"])
        self.assertEqual(os.path.basename(argv()[-1]), "document.pdf")

    def test_no_picture_files_when_not_asked(self):
        result, files = convert("hedge.pdf", page_document(), pictures=False)
        self.assertEqual((files, result["pictures"]), ([], []))
        self.assertIn("Side branch", result["markdown"])

    def test_a_schema_one_step_ahead_is_read(self):
        ours = DoclingDocument.model_fields["version"].default
        major, minor, _ = (int(x) for x in ours.split("."))
        result, _ = convert("hedge.pdf", page_document(), version=f"{major}.{minor + 1}.0")
        self.assertIn("Pruning the hedge", result["markdown"])

    def test_a_cmyk_picture_becomes_a_png(self):
        doc = DoclingDocument(name="p")
        doc.add_page(page_no=1, size=Size(width=600, height=800))
        # A CMYK JPEG, as a Word document stores a print-ready photo.
        buf = io.BytesIO()
        Image.new("CMYK", (30, 20), (0, 200, 200, 0)).save(buf, format="JPEG")
        uri = "data:image/jpeg;base64," + base64.b64encode(buf.getvalue()).decode()
        doc.add_picture(image=ImageRef(mimetype="image/jpeg", dpi=72, size=Size(width=30, height=20), uri=uri), prov=prov(1, 10, 10, 100, 80))
        _, files = convert("photo.docx", doc)
        self.assertEqual(Image.open(io.BytesIO(files[0][1])).mode, "RGB")

    def test_a_picture_pillow_does_not_read_leaves_the_document(self):
        doc = DoclingDocument(name="p")
        doc.add_page(page_no=1, size=Size(width=600, height=800))
        doc.add_text(DocItemLabel.TEXT, "Before the drawing.")
        # A metafile's bytes under a picture's name, as an old drawing comes.
        uri = "data:image/png;base64," + base64.b64encode(b"\x01\x00\x00\x00 not a picture Pillow knows").decode()
        doc.add_picture(image=ImageRef(mimetype="image/png", dpi=72, size=Size(width=30, height=20), uri=uri))
        with self.assertLogs(server.log, "WARNING"):
            result, files = convert("drawing.docx", doc)
        self.assertEqual(files, [])
        self.assertIn("Before the drawing.", result["markdown"])

    def test_headings_past_the_sixth_level_come_up(self):
        doc = DoclingDocument(name="p")
        doc.add_heading("Deep", level=8)
        md = convert("deep.docx", doc)[0]["markdown"]
        self.assertIn("###### Deep", md)
        self.assertNotIn("####### ", md)


class Warnings(unittest.TestCase):
    def said(self, name, doc, **kw):
        return convert(name, doc, **kw)[0]["warnings"]

    def test_nothing_left_out(self):
        self.assertEqual(self.said("hedge.pdf", page_document()), [])

    def test_pages(self):
        doc = page_document()
        doc.add_page(page_no=2, size=Size(width=600, height=800))
        doc.add_page(page_no=4, size=Size(width=600, height=800))
        doc.add_text(DocItemLabel.TEXT, "The last page", prov=prov(4, 50, 50, 300, 70))
        self.assertEqual(self.said("hedge.pdf", doc, mode="pages 5"), [
            "left out: pages 3, 5, which could not be read",
            "nothing found on page 2: blank, or not readable",
        ])
        self.assertEqual(self.said("hedge.pdf", doc, mode="pages 5", max_pages=2, ocr=False), [
            "nothing found on page 2: blank, or not readable without ocr, which is off",
        ])
        self.assertEqual(self.said("hedge.docx", doc), [])

    def test_a_picture_without_a_file(self):
        doc = page_document()
        doc.add_picture(prov=prov(1, 50, 500, 400, 600))
        self.assertEqual(self.said("hedge.pdf", doc), ["left out: 1 picture or drawing that could not become an image file"])
        self.assertEqual(self.said("hedge.pdf", doc, pictures=False), [])

    def test_a_chart_whose_numbers_are_a_table(self):
        doc = page_document()
        chart = TableData(num_rows=1, num_cols=1, table_cells=[TableCell(text="3.5", start_row_offset_idx=0, end_row_offset_idx=1, start_col_offset_idx=0, end_col_offset_idx=1)])
        doc.add_picture(prov=prov(1, 50, 500, 400, 600)).meta = PictureMeta(tabular_chart=TabularChartMetaField(chart_data=chart))
        self.assertEqual(self.said("hedge.pdf", doc), [])

    def test_a_page_docling_rs_does_not_find(self):
        doc = page_document()
        doc.add_page(page_no=2, size=Size(width=600, height=800))
        doc.add_picture(image=picture(), prov=prov(2, 50, 50, 300, 70))
        data = pdf(CATALOG, (2, b"<</Type /Pages /Kids [3 0 R 4 0 R 5 0 R 6 0 R]>>"), (3, PAGE), (5, PAGE), (6, PAGE))
        doc.add_page(page_no=3, size=Size(width=600, height=800))
        result = convert("hedge.pdf", doc, mode="pages 3", max_pages=None, data=data)[0]
        # The pages keep the numbers they have in the file.
        self.assertEqual(result["warnings"], ["left out: page 2, which could not be read", "nothing found on page 4: blank, or not readable"])
        self.assertEqual([p["page"] for p in result["pictures"]], [1, 3])

    def test_the_form_of_a_pdf(self):
        fields = b"<</Subtype /Widget /FT /Tx /V (%s)>>"
        data = pdf(CATALOG, (2, b"<</Type /Pages /Kids [3 0 R]>>"), (3, b"<</Type /Page /Annots [4 0 R 5 0 R]>>"), (4, fields % b"Top  shoot"), (5, fields % b"Marigold"))
        self.assertEqual(self.said("form.pdf", page_document(), data=data), ["left out: the values of 2 form fields, which docling-rs does not read in a pdf"])
        # Printed flat, its values are in the text.
        self.assertEqual(self.said("form.pdf", page_document(), data=data.replace(b"Marigold", b"Old wood")), [])

    def test_the_notes_of_a_ppt(self):
        data = ppt({1: notes("Thank the volunteers")})
        slides = {"notes": True, "slide_label": "Slide", "notes_label": "Notes"}
        self.assertEqual(self.said("beds.ppt", page_document(), data=data, slides=slides), ["left out: the speaker notes of 1 slide, which docling-rs does not read in a ppt"])
        self.assertEqual(self.said("beds.ppt", page_document(), data=data, slides={**slides, "notes": False}), [])

    def test_a_pdf_without_pages(self):
        with self.assertRaisesRegex(server.ConvertError, "hedge.pdf has no pages"):
            self.said("hedge.pdf", DoclingDocument(name="hedge"), mode="pages 0")

    def test_comments(self):
        doc = page_document()
        group = doc.add_group(label=GroupLabel.COMMENT_SECTION, name="comment-0", content_layer=ContentLayer.NOTES)
        doc.add_text(DocItemLabel.TEXT, "Which frost?", parent=group, content_layer=ContentLayer.NOTES)
        self.assertEqual(self.said("hedge.docx", doc), ["left out: 1 comment"])


class Limit(unittest.TestCase):
    """A PDF of more pages than the plugin converts is refused, not cut."""

    WORDS = ("has 300 pages, more than the 200 converted at most (CONVERT_MAX_PAGES): "
             "split it, raise the limit, or ask for the first ones with max_pages")

    def call(self, mode, **settings):
        prepare(page_document(), mode)
        f = {"name": "manual.pdf", "data": base64.b64encode(b"%PDF-1.4").decode()}
        return asyncio.run(server.call_tool("convert", {"file": f, **settings}))

    def test_refused_before_it_is_read(self):
        start = time.monotonic()
        r = self.call("long")
        self.assertLess(time.monotonic() - start, 20)
        self.assertTrue(r.is_error)
        self.assertEqual(r.content[0].text, "manual.pdf " + self.WORDS)
        with open(PID) as f, self.assertRaises(ProcessLookupError):
            os.kill(int(f.read()), 0)
        self.assertNotIn("--pages", argv())

    def test_refused_when_it_ends_at_once(self):
        self.assertEqual(self.call("pages 300").content[0].text, "manual.pdf " + self.WORDS)

    def test_the_first_pages_when_asked(self):
        r = self.call("pages 1", max_pages=20)
        self.assertFalse(r.is_error, r.content)
        self.assertEqual(argv()[argv().index("--pages") + 1], "1-20")
        # More than the limit is as not asked.
        self.assertEqual(self.call("pages 300", max_pages=250).content[0].text, "manual.pdf " + self.WORDS)

    def test_up_to_the_limit(self):
        self.assertFalse(self.call("pages 200").is_error)


class TrackedChanges(unittest.TestCase):
    """The text as with all changes accepted, as docling gives it."""

    def test_what_docling_rs_is_asked(self):
        ole = server.OLE_MAGIC + b"..."
        for name, data in (("hedge.doc", ole), ("hedge.docx", NOTES), ("hedge.odt", b"PK"), ("hedge.rtf", ole)):
            convert(name, page_document(), data=data)
            got = argv()
            self.assertEqual(got[got.index("--track-changes") + 1], "accept", name)
        convert("hedge.pdf", page_document())
        self.assertNotIn("--track-changes", argv())

    def test_an_rtf_whatever_its_name(self):
        for name in ("hedge.rtf", "hedge.doc"):
            result, _ = convert(name, page_document(), data=rb"{\rtf1 Cut in {\deleted April{\footnote Or May.}}{\revised March}}")
            self.assertEqual(argv()[-1].rsplit(".", 1)[-1], "rtf")
            with open(GIVEN, "rb") as f:
                self.assertEqual(f.read(), rb"{\rtf1 Cut in {\deleted }{\revised March}}")
            self.assertEqual(result["warnings"], [])

    def test_an_rtf_that_takes_too_long(self):
        data = rb"{\rtf1 Cut in {\deleted April}{\revised March}}"
        with mock.patch.object(server.gaps, "SECONDS", -1):
            result, _ = convert("hedge.rtf", page_document(), data=data)
        with open(GIVEN, "rb") as f:
            self.assertEqual(f.read(), data)
        self.assertEqual(result["warnings"], ["the tracked changes took too long to read: text they deleted may be here"])


class Notes(unittest.TestCase):
    def document(self, *notes: str) -> DoclingDocument:
        doc = DoclingDocument(name="hedge")
        doc.add_heading(f"Hedge{documents._mark('1')}")
        doc.add_text(DocItemLabel.TEXT, "Cut in March.")
        for text in notes:
            doc.add_text(DocItemLabel.FOOTNOTE, text, content_layer=ContentLayer.FURNITURE)
        return doc

    def test_a_docx(self):
        result, _ = convert("hedge.docx", self.document(documents._mark("1") + "Any hedge."), data=NOTES)
        self.assertEqual(result["markdown"], "## Hedge[^1]\n\nCut in March.\n\n[^1]: Any hedge.\n")
        self.assertEqual((result["title"], result["warnings"]), ("Hedge", []))
        with zipfile.ZipFile(GIVEN) as z:
            self.assertIn(documents._mark("e1").encode(), z.read("word/document.xml"))

    def test_with_macros_and_a_template(self):
        """docling-rs is given a plain docx, without the macros."""
        for name, data in (("hedge.docm", with_macros(NOTES)), ("hedge.dotx", kind_of_main(NOTES, documents.WORD_MAIN[2]))):
            result, _ = convert(name, self.document(documents._mark("1") + "Any hedge."), data=data)
            self.assertIn("[^1]: Any hedge.", result["markdown"])
            self.assertTrue(argv()[-1].endswith("/hedge.docx"), argv()[-1])
            with zipfile.ZipFile(GIVEN) as z:
                self.assertIn(documents.WORD_MAIN[0].encode(), z.read("[Content_Types].xml"))
                self.assertNotIn("word/vbaProject.bin", z.namelist())

    def test_a_doc(self):
        """docling-rs gives the notes of a doc or an odt without their
        places."""
        result, _ = convert("hedge.doc", self.document("Any hedge."), data=b"\xd0\xcf")
        self.assertTrue(result["markdown"].endswith("Cut in March.\n\n[^1]\n\n[^1]: Any hedge.\n"), result["markdown"])
        self.assertEqual(result["warnings"], ["1 footnote or endnote called at the end of the text: its place is not known"])

    def test_an_rtf(self):
        data = rb"{\rtf1 {\*\ftnsep -}Cut{\footnote In March.} it{\footnote\ftnalt Now.}\par}"
        result, _ = convert("hedge.rtf", self.document(), data=data)
        self.assertEqual(result["warnings"], ["left out: 2 footnotes or endnotes, which docling-rs does not read in an rtf"])
        self.assertEqual(convert("hedge.rtf", self.document(), data=rb"{\rtf1 Cut}")[0]["warnings"], [])


class ImageAsPdf(unittest.TestCase):
    def given(self, name: str, **settings) -> bytes:
        prepare(page_document())
        buf = io.BytesIO()
        Image.new("L", (80, 120), 255).save(buf, "PNG" if name.endswith("png") else "JPEG")
        f = {"name": name, "data": base64.b64encode(buf.getvalue()).decode()}
        r = asyncio.run(server.call_tool("convert", {"file": f, **settings}))
        self.assertFalse(r.is_error, r.content)
        with open(GIVEN, "rb") as g:
            return g.read()

    def test_a_scan_goes_as_it_is(self):
        self.assertTrue(self.given("scan.jpg").startswith(b"\xff\xd8"))
        self.assertTrue(self.given("scan.png", image_as_pdf=False).startswith(b"\x89PNG"))

    def test_as_the_page_of_a_pdf_when_asked(self):
        for name in ("scan.jpg", "scan.jpeg", "scan.png"):
            self.assertEqual(boxes(self.given(name, image_as_pdf=True)), [(561, 842)])


class Tiff(unittest.TestCase):
    """docling-rs reads the first page of a TIFF alone: it is given a PDF."""

    def convert(self, pages: int, **kw):
        buf = io.BytesIO()
        Image.new("1", (80, 120), 1).save(buf, "TIFF", save_all=True, append_images=[Image.new("L", (80, 120), 255)] * (pages - 1))
        result, _ = convert("scan.tiff", page_document(), mode=f"pages {min(pages, kw.get('max_pages') or pages)}", data=buf.getvalue(), **kw)
        with open(GIVEN, "rb") as f:
            return result, f.read()

    def test_every_page(self):
        result, given = self.convert(3, max_pages=None)
        self.assertTrue(given.startswith(b"%PDF-"))
        self.assertEqual(boxes(given), [(561, 842)] * 3)
        self.assertEqual(result["warnings"], ["left out: pages 2-3, which could not be read"])

    def test_the_first_ones(self):
        self.assertEqual(len(boxes(self.convert(3, max_pages=1)[1])), 1)

    def test_past_the_limit(self):
        with mock.patch.object(server, "MAX_PAGES", 2), self.assertRaisesRegex(server.ConvertError, "^scan.tiff has 3 pages, more than the 2 converted"):
            self.convert(3, max_pages=None)


class Slides(unittest.TestCase):
    def deck(self) -> DoclingDocument:
        doc = DoclingDocument(name="deck")
        for n in (1, 2, 3):
            doc.add_page(page_no=n, size=Size(width=960, height=540))
            doc.add_title(f"Bed {n}", prov=prov(n, 40, 30, 900, 80))
            doc.add_text(DocItemLabel.TEXT, f"Sow row {n} in April.", prov=prov(n, 40, 120, 900, 160))
            doc.add_text(DocItemLabel.TEXT, "Allotment Society", prov=prov(n, 40, 500, 400, 520))
            doc.add_text(DocItemLabel.TEXT, f"Mention the frost on bed {n}.\nThen the netting.", prov=prov(n, 0, 0, 1, 1),
                         content_layer=ContentLayer.NOTES)
        return doc

    def test_a_section_per_slide_with_its_notes(self):
        slides = {"notes": True, "slide_label": "Slide", "notes_label": "Notes"}
        result, _ = convert("beds.pptx", self.deck(), slides=slides, data=b"not a deck python-pptx opens")
        md = result["markdown"]
        self.assertIn("## Slide 2 — Bed 2", md)
        self.assertIn("Sow row 2 in April.", md)
        self.assertIn("> **Notes**: Mention the frost on bed 2.\n>\n> Then the netting.", md)
        self.assertNotIn("Allotment Society", md)  # on every slide: a footer
        self.assertEqual((result["title"], result["pages"]), ("Bed 1", 3))

    def test_without_notes_and_with_other_words(self):
        slides = {"notes": False, "slide_label": "Diapositiva", "notes_label": "Note"}
        md = convert("beds.pptx", self.deck(), slides=slides, data=b"x")[0]["markdown"]
        self.assertIn("## Diapositiva 3 — Bed 3", md)
        self.assertNotIn("frost", md)


    def test_a_video_on_a_slide_is_its_poster(self):
        """docling.rs since 2.98 writes a slide's video or sound as a track,
        which the docling-core here does not know."""
        doc = self.deck()
        doc.add_picture(image=picture("blue"), prov=prov(2, 40, 200, 400, 400))
        doc.add_picture(image=picture("green"), prov=prov(2, 40, 420, 400, 480))
        doc.add_picture(prov=prov(3, 40, 200, 80, 240))  # a sound without an icon
        prepare(doc)
        data = doc.export_to_dict()
        clip, still, sound = data["pictures"]
        still["self_ref"] = "#/pictures/0"
        data["pictures"] = [still]
        data["tracks"] = [
            {**clip, "self_ref": "#/tracks/0", "label": "track", "video": {"mimetype": "video/mp4", "uri": "ppt/media/media1.mp4"}},
            {**sound, "self_ref": "#/tracks/1", "label": "track", "audio": {"mimetype": "audio/mpeg", "uri": "ppt/media/media2.mp3"}},
        ]
        refs = {"#/pictures/0": "#/tracks/0", "#/pictures/1": "#/pictures/0", "#/pictures/2": "#/tracks/1"}
        for child in data["body"]["children"]:
            child["$ref"] = refs.get(child["$ref"], child["$ref"])
        with open(DOC_JSON, "w", encoding="utf-8") as f:
            json.dump(data, f)
        slides = {"notes": True, "slide_label": "Slide", "notes_label": "Notes"}
        result, files = convert("beds.pptx", slides=slides, data=b"x")
        self.assertRegex(result["markdown"], r"Sow row 2 in April\.\n\n!\[\]\(fig-1\.png\)\n\n!\[\]\(fig-2\.png\)")
        self.assertEqual([Image.open(io.BytesIO(b)).getpixel((0, 0)) for _, b in files], [(0, 0, 255), (0, 128, 0)])
        self.assertIn("Sow row 3 in April.", result["markdown"])

    def test_a_deck_without_pages_keeps_its_text(self):
        # docling-rs gives a ppt and an odp no pages and no provenance.
        doc = DoclingDocument(name="old")
        doc.add_title("Quarter results")
        doc.add_text(DocItemLabel.TEXT, "Goals reached")
        doc.add_text(DocItemLabel.TEXT, "Slow down here", content_layer=ContentLayer.NOTES)
        doc.add_title("Second slide")
        slides = {"notes": True, "slide_label": "Slide", "notes_label": "Notes"}
        for name in ("old.ppt", "old.odp"):
            result, _ = convert(name, doc, slides=slides)
            self.assertEqual(result["markdown"], "# Quarter results\n\nGoals reached\n\nSlow down here\n\n# Second slide\n")
            self.assertEqual((result["title"], result["pages"]), ("Quarter results", 0))
        self.assertNotIn("Slow down", convert("old.odp", doc, slides={**slides, "notes": False})[0]["markdown"])


class Failures(unittest.TestCase):
    def test_docling_rs_fails(self):
        with self.assertRaises(server.ConvertError) as e:
            convert("broken.pdf", page_document(), mode="fail")
        self.assertIn("exit 2", str(e.exception))
        self.assertIn("the file is not a PDF", str(e.exception))

    def test_the_reason_comes_alone(self):
        with self.assertRaises(server.ConvertError) as e:
            convert("hedge.pdf", page_document(), mode="locked")
        self.assertEqual(str(e.exception), "docling-rs could not convert hedge.pdf (exit 1: pdf: the PDF is encrypted: a password is required)")

    def test_a_document_that_takes_too_much_memory(self):
        with self.assertRaises(server.ConvertError) as e:
            convert("wide.png", page_document(), mode="killed")
        self.assertIn("wide.png: docling-rs was killed at work, most likely for want of memory", str(e.exception))

    def test_what_it_wrote_is_no_document(self):
        with self.assertRaises(server.ConvertError) as e:
            convert("odd.pdf", page_document(), mode="garbage")
        self.assertIn("not a document docling-core reads", str(e.exception))

    def test_a_kind_it_does_not_take(self):
        with self.assertRaises(server.ConvertError):
            server.file_name({"name": "movie.mp4"})
        self.assertEqual(server.file_name({"name": "dir/old.DOC"}), "old.DOC")


class Tool(unittest.TestCase):
    def call(self, name, arguments):
        return asyncio.run(server.call_tool(name, arguments))

    def test_the_manifest(self):
        m = self.call("gosidian_manifest", {})
        self.assertEqual((m["name"], m["gosidian"], [n["name"] for n in m["nodes"]]), ("docling-rs", 1, ["convert"]))
        self.assertEqual(m["permissions"], {"files": True, "network": ["gosidian"]})
        settings = m["nodes"][0]["input_schema"]["properties"]
        self.assertNotIn("pdf_backend", settings)
        self.assertNotIn("office", settings)

    def test_a_document_in_base64_comes_back_with_its_pictures(self):
        prepare(page_document())
        data = base64.b64encode(b"%PDF-1.4").decode()
        result = self.call("convert", {"file": {"name": "hedge.pdf", "data": data}, "max_pages": 3})
        self.assertFalse(result.is_error)
        self.assertEqual(result.structured_content["pages"], 1)
        self.assertEqual([c.type for c in result.content], ["text", "resource"])
        self.assertEqual(str(result.content[1].resource.uri), "file:///fig-1.png")
        self.assertEqual(argv()[argv().index("--pages") + 1], "1-3")

    def test_a_failure_is_a_tool_error(self):
        prepare(page_document(), mode="fail")
        result = self.call("convert", {"file": {"name": "hedge.pdf", "data": base64.b64encode(b"x").decode()}})
        self.assertTrue(result.is_error)
        self.assertIn("docling-rs could not convert hedge.pdf", result.content[0].text)
        self.assertTrue(self.call("convert", {"file": {"name": "movie.mp4", "data": "eA=="}}).is_error)


class Leaver:
    """The request of who goes away once docling-rs is at work."""

    async def is_disconnected(self):
        return os.path.exists(PID)


class Stops(unittest.TestCase):
    def setUp(self):
        prepare(page_document(), "slow")
        if os.path.exists(PID):
            os.remove(PID)

    def assert_nothing_left(self, before):
        with open(PID) as f:
            self.assertFalse(os.path.exists(f"/proc/{f.read()}"), "docling-rs is still at work")
        self.assertEqual(set(pathlib.Path(tempfile.gettempdir()).glob("docling-rs-*")), before)

    def test_who_goes_away_leaves_no_work(self):
        before = set(pathlib.Path(tempfile.gettempdir()).glob("docling-rs-*"))
        ctx = SimpleNamespace(request=Leaver())
        args = SimpleNamespace(name="convert", arguments={"file": {"name": "hedge.pdf", "data": "JVBERi0="}})
        t = time.monotonic()
        r = asyncio.run(server.on_call_tool(ctx, args))
        self.assertLess(time.monotonic() - t, 20)
        self.assertTrue(r.is_error)
        self.assertIn("went away", r.content[0].text)
        self.assert_nothing_left(before)
        self.assertEqual(server._slots.value, server.WORKERS)

    def test_a_document_past_its_time(self):
        before = set(pathlib.Path(tempfile.gettempdir()).glob("docling-rs-*"))
        with mock.patch.object(server, "TIMEOUT", 1):
            r = asyncio.run(server.call_tool("convert", {"file": {"name": "hedge.pdf", "data": "JVBERi0="}}))
        self.assertIn("hedge.pdf: docling-rs took more than 1 s", r.content[0].text)
        self.assert_nothing_left(before)


if __name__ == "__main__":
    unittest.main()
