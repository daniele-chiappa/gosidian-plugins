"""Tests of the files that do not open, or that docling would read in part:
python -m unittest test_files (scripts/test.sh runs them). docling's
converter is a stand-in where it would load models."""

import asyncio
import base64
import io
import os
import pathlib
import sys
import tempfile
import time
import unittest
import unittest.mock as mock
import zipfile
from types import SimpleNamespace

from PIL import Image

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import server  # noqa: E402


def pdf(pages: list[str], more: str = "", page: str = "", catalog: str = "", box: str = "0 0 612 792") -> bytes:
    """A PDF with a line of text on each page, more objects from number 100
    on, and more keys in its pages and in its catalog. It has no table of
    the offsets, which PDFium makes again."""
    objs = {1: f"<< /Type /Catalog /Pages 2 0 R {catalog} >>", 3: "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"}
    kids = []
    for i, text in enumerate(pages):
        n = 10 + 2 * i
        stream = f"BT /F1 12 Tf 72 720 Td ({text}) Tj ET"
        objs[n] = f"<< /Length {len(stream)} >>\nstream\n{stream}\nendstream"
        objs[n + 1] = f"<< /Type /Page /Parent 2 0 R /MediaBox [{box}] /Resources << /Font << /F1 3 0 R >> >> /Contents {n} 0 R {page} >>"
        kids.append(f"{n + 1} 0 R")
    objs[2] = f"<< /Type /Pages /Kids [{' '.join(kids)}] /Count {len(kids)} >>"
    body = "".join(f"{n} 0 obj\n{o}\nendobj\n" for n, o in sorted(objs.items()))
    return f"%PDF-1.7\n{body}{more}trailer\n<< /Size 200 /Root 1 0 R >>\nstartxref\n0\n%%EOF\n".encode()


LOCKED_PDF = pdf(["secret"]).replace(b"/Root 1 0 R", b"/Root 1 0 R /ID [<%s> <%s>] /Encrypt << /Filter /Standard /V 1 /R 2 /P -4 /O <%s> /U <%s> >>"
                                     % (b"11" * 16, b"11" * 16, b"22" * 32, b"33" * 32))


def ole(*parts: bytes) -> bytes:
    """An OLE file's magic and sectors, enough for what the plugin looks at."""
    return server.OLE_MAGIC.ljust(512, b"\0") + b"".join(p.ljust(512, b"\0") for p in parts)


class Converter:
    """docling's converter: keeps what it was asked, and fails with error."""

    def __init__(self, error="its reader could not load the document"):
        self.error = error

    def __call__(self, *_args):
        return self

    def convert(self, source, **kw):
        self.source, self.asked = source, kw
        if isinstance(self.error, Exception):
            raise self.error
        return SimpleNamespace(document=None, status=SimpleNamespace(name="FAILURE"), errors=[SimpleNamespace(error_message=self.error)])


def reason(name: str, data: bytes, converter=None, **settings) -> str:
    """The error of a document the plugin does not convert."""
    with mock.patch.object(server, "converter", converter or Converter()):
        r = asyncio.run(server.call_tool("convert", {"file": {"name": name, "data": base64.b64encode(data).decode()}} | settings))
    if not r.is_error:
        raise AssertionError(f"{name} was converted")
    return r.content[0].text


class ReasonsTest(unittest.TestCase):
    def test_a_pdf(self):
        self.assertEqual(reason("a.pdf", LOCKED_PDF), "a.pdf: the PDF asks for a password to be opened: save it without one")
        self.assertIn("a.pdf: the PDF is damaged or cut short", reason("a.pdf", pdf(["one"])[:40]))
        self.assertEqual(reason("a.pdf", b"<html>Session expired</html>"), "a.pdf: not a PDF, whatever its name says")
        self.assertIn("docling could not convert a.pdf: its reader", reason("a.pdf", pdf(["one"])))

    def test_an_office_document(self):
        packed = ole("EncryptedPackage".encode("utf-16-le"))
        for name, fails in (("a.xlsx", RuntimeError("Command '['/usr/bin/libreoffice']' returned non-zero exit status 1.")), ("a.pptx", "x")):
            self.assertEqual(reason(name, packed, Converter(fails)), f"{name}: the document asks for a password to be opened: save it without one")
        self.assertIn("a.xlsx: the document is damaged or cut short", reason("a.xlsx", b"PK\x03\x04 and no more"))
        self.assertIn("a.pptx: not a pptx", reason("a.pptx", b"hello"))

    def test_the_older_ones(self):
        fib = b"\xec\xa5" + bytes(8) + b"\x00\x01"
        for data, want in ((ole(b"", fib), True), (ole(b"", fib[:-1] + b"\0"), False), (ole(b"\x09\x08\x10\x00" + bytes(16) + b"\x2f\x00\x06\x00"), True),
                           (ole(b"\x09\x08\x10\x00" + bytes(16) + b"\x42\x00"), False), (ole(bytes(12) + b"\xdf\xc4\xd1\xf3"), True), (b"plain", False)):
            self.assertEqual(server.locked(data), want)
        failed = SimpleNamespace(returncode=1, stdout="", stderr="Error: source file could not be loaded")
        with tempfile.TemporaryDirectory() as into, mock.patch.object(server, "SOFFICE", "/usr/bin/soffice"), mock.patch.object(server, "run_office", return_value=failed):
            path = pathlib.Path(into) / "a.doc"
            path.write_bytes(ole(fib))
            with self.assertRaisesRegex(server.ConvertError, "a.doc: the document asks for a password"):
                server.office_convert(path, into, "docx")


class PagesTest(unittest.TestCase):
    def test_the_first_pages(self):
        c = Converter()
        reason("a.pdf", pdf(["one", "two", "three"]), c, max_pages=2)
        self.assertEqual(c.asked["page_range"], (1, 2))
        self.assertNotIn("max_num_pages", c.asked)

    def test_a_document_past_the_limit(self):
        # Not asked for its first pages, it is not cut without a word.
        c = Converter("Document has 300 pages, exceeding the max_num_pages limit of 200.")
        said = reason("a.pdf", pdf(["one"]), c)
        self.assertEqual(c.asked["max_num_pages"], server.MAX_PAGES)
        self.assertIn("a.pdf has 300 pages", said)
        self.assertIn("DOCLING_MAX_PAGES", said)
        reason("a.pdf", pdf(["one"]), c, max_pages=server.MAX_PAGES + 1)
        self.assertEqual(c.asked["max_num_pages"], server.MAX_PAGES)


class WarningsTest(unittest.TestCase):
    def convert(self, failed=(), count=4, **kw):
        """Four pages asked of a PDF: one with a text, one that failed, one
        with nothing on it, one with a picture that has no file."""
        from docling.datamodel.base_models import InputFormat
        from docling_core.types.doc import BoundingBox, DocItemLabel, DoclingDocument, ProvenanceItem, Size

        def on(page):
            return ProvenanceItem(page_no=page, bbox=BoundingBox(l=0, t=0, r=9, b=9), charspan=(0, 1))

        doc = DoclingDocument(name="a")
        for n in range(1, 5):
            doc.add_page(page_no=n, size=Size(width=600, height=800))
        doc.add_text(DocItemLabel.TEXT, "Prune in March", prov=on(1))
        doc.add_picture(prov=on(4))
        result = SimpleNamespace(document=doc, status=SimpleNamespace(name="PARTIAL_SUCCESS"), errors=[SimpleNamespace(page_no=n) for n in failed], input=SimpleNamespace(format=InputFormat.PDF, page_count=count))
        args = dict(pictures=True, max_pages=None) | kw
        with mock.patch.object(server, "converter", lambda *a, **k: SimpleNamespace(convert=lambda *a, **k: result)):
            return server.convert_sync("a.pdf", pdf(["x"] * 4), 1 << 20, True, args["pictures"], args["max_pages"], 2.0, "pypdfium", None, False)[0]["warnings"]

    def test_pages_and_pictures(self):
        self.assertEqual(self.convert(failed=[2]), [
            "left out: page 2, which could not be read",
            "nothing found on page 3: blank, or not readable",
            "left out: 1 picture or drawing that could not become an image file",
        ])

    def test_pages_docling_does_not_give(self):
        self.assertEqual(self.convert(count=6)[0], "left out: pages 5-6, which could not be read")

    def test_what_was_not_asked_is_not_said(self):
        self.assertEqual(self.convert(count=9, max_pages=4, pictures=False), ["nothing found on pages 2-3: blank, or not readable"])


class TiffTest(unittest.TestCase):
    """A TIFF goes to docling as it is, but for one of 32 bits a sample."""

    def call(self, *pages, **settings):
        """What docling is given, or the reason of a failure."""
        given = []

        def convert_sync(name, source, *args):
            given.append((name, pathlib.Path(source).name, pathlib.Path(source).read_bytes()[:5]))
            return {"markdown": "", "title": "", "pages": 1, "tables": 0, "pictures": [], "warnings": []}, []

        buf = io.BytesIO()
        pages[0].save(buf, "TIFF", save_all=True, append_images=pages[1:])
        f = {"name": "scan.tif", "data": base64.b64encode(buf.getvalue()).decode()}
        with mock.patch.object(server, "convert_sync", convert_sync):
            r = asyncio.run(server.call_tool("convert", {"file": f} | settings))
        return r.content[0].text if r.is_error else given[0]

    def test_the_file_docling_reads(self):
        self.assertEqual(self.call(Image.new("1", (8, 8)), Image.new("I;16", (8, 8)))[:2], ("scan.tif", "scan.tif"))
        self.assertEqual(self.call(Image.new("L", (8, 8)), Image.new("F", (8, 8))), ("scan.tif", "image.pdf", b"%PDF-"))

    def test_past_the_limit(self):
        with mock.patch.object(server, "MAX_PAGES", 2):
            three = [Image.new("F", (8, 8))] * 3
            self.assertIn("scan.tif has 3 pages, sheets or slides, more than the 2 converted at most", self.call(*three))
            self.assertEqual(self.call(*three, max_pages=1)[1], "image.pdf")


class PdfTest(unittest.TestCase):
    """What the plugin does to a PDF before docling reads it."""

    FIELD = ("100 0 obj\n<< /Type /Annot /Subtype /Widget /FT /Tx /T (name) /F 4 /Rect [72 400 300 430] /DA (/F1 12 Tf 0 g) %s >>\nendobj\n")
    KEYS = {"page": "/Annots [100 0 R]", "catalog": "/AcroForm << /Fields [100 0 R] /DR << /Font << /F1 3 0 R >> >> /DA (/F1 12 Tf 0 g) /NeedAppearances true >>"}

    def text(self, data) -> str:
        import pypdfium2 as pdfium

        doc = pdfium.PdfDocument(data)
        try:
            return doc[0].get_textpage().get_text_bounded()
        finally:
            doc.close()

    def test_a_form_keeps_its_values(self):
        c = Converter()
        data = pdf(["Name"], self.FIELD % "/V (Rosa Quercini)", **self.KEYS)
        self.assertNotIn("Quercini", self.text(data))
        reason("form.pdf", data, c)
        got = c.source.stream.getvalue()
        self.assertIn("Quercini", self.text(got))
        self.assertIn("Name", self.text(got))

    def test_any_other_pdf_goes_as_it_is(self):
        for data in (pdf(["Name"], self.FIELD % "", **self.KEYS), pdf(["Name"])):
            c = Converter()
            reason("form.pdf", data, c)
            self.assertEqual(c.source.stream.getvalue(), data)

    def test_a_page_too_large_to_be_drawn(self):
        c = Converter()
        wide = pdf(["poster"], box="0 0 14400 14400")
        self.assertIn("wide.pdf: page 1 is 508 x 508 cm, too large", reason("wide.pdf", wide, c))
        self.assertFalse(hasattr(c, "asked"))
        reason("a0.pdf", pdf(["poster"], box="0 0 2384 3370"), c)
        self.assertTrue(c.asked)
        # Past the pages asked for, it is not drawn.
        two = pdf(["one", "two"]).replace(b"[0 0 612 792]", b"[0 0 14400 14400]").replace(b"[0 0 14400 14400]", b"[0 0 612 792]", 1)
        c = Converter()
        reason("two.pdf", two, c, max_pages=1)
        self.assertEqual(c.asked["page_range"], (1, 1))


class ChangesTest(unittest.TestCase):
    """A Word document with tracked changes, read as if they were accepted."""

    BODY = (
        '<w:p><w:r><w:t xml:space="preserve">Before </w:t></w:r><w:ins w:id="1"><w:r><w:t>new</w:t></w:r></w:ins><w:del w:id="2"><w:r><w:delText>old</w:delText></w:r></w:del></w:p>'
        '<w:p><w:moveTo w:id="3"><w:r><w:t>moved here</w:t></w:r></w:moveTo></w:p>'
        '<w:p><w:moveFrom w:id="4"><w:r><w:t>moved away</w:t></w:r></w:moveFrom></w:p>'
        '<w:p><w:pPr><w:jc w:val="left"/><w:rPr><w:del w:id="5"/></w:rPr></w:pPr><w:r><w:t xml:space="preserve">first half </w:t></w:r></w:p>'
        '<w:p><w:pPr><w:rPr><w:ins w:id="6"/></w:rPr></w:pPr><w:r><w:t>second half</w:t></w:r></w:p>'
        '<w:tbl><w:tr><w:tc><w:p><w:r><w:t>kept row</w:t></w:r></w:p></w:tc></w:tr>'
        '<w:tr><w:trPr><w:del w:id="7"/></w:trPr><w:tc><w:p><w:del w:id="8"><w:r><w:delText>gone row</w:delText></w:r></w:del></w:p></w:tc></w:tr></w:tbl>'
        '<w:tbl><w:tr><w:trPr><w:del w:id="9"/></w:trPr><w:tc><w:p/></w:tc></w:tr></w:tbl><w:p/>')

    def docx(self, folder: str, body: str) -> pathlib.Path:
        path = pathlib.Path(folder) / "a.docx"
        with zipfile.ZipFile(path, "w") as z:
            z.writestr("[Content_Types].xml", "<Types/>")
            z.writestr("word/document.xml", '<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>' + body + "</w:body></w:document>")
        return path

    def paragraphs(self, path) -> list[str]:
        from lxml import etree

        with zipfile.ZipFile(path) as z:
            self.assertEqual(z.namelist(), ["[Content_Types].xml", "word/document.xml"])
            root = etree.fromstring(z.read("word/document.xml"))
        self.tables = len(root.findall(".//{*}tbl"))
        return ["".join(p.itertext()) for p in root.iter("{*}p")]

    def test_accepted(self):
        with tempfile.TemporaryDirectory() as d:
            got = server.accept_changes(self.docx(d, self.BODY), d)
            self.assertEqual(got.name, "a.docx")
            self.assertEqual(self.paragraphs(got), ["Before new", "moved here", "", "first half second half", "kept row", ""])
            self.assertEqual(self.tables, 1)

    def test_a_document_without_changes_is_not_touched(self):
        with tempfile.TemporaryDirectory() as d:
            path = self.docx(d, "<w:p><w:r><w:t>all</w:t></w:r></w:p>")
            self.assertIs(server.accept_changes(path, d), path)
            path.write_bytes(b"PK no zip")
            self.assertIs(server.accept_changes(path, d), path)

    def test_both_ways(self):
        # Read as docx or through PDF, and a doc LibreOffice made a docx of.
        sent = []

        def office_convert(path, into, target):
            sent.append((path.parent.name, target))
            made = pathlib.Path(into) / "made"
            made.mkdir(exist_ok=True)
            return self.docx(str(made), self.BODY)

        with tempfile.TemporaryDirectory() as d, mock.patch.object(server, "SOFFICE", "/usr/bin/soffice"), mock.patch.object(server, "office_convert", office_convert):
            path = self.docx(d, self.BODY)
            self.assertIn("moved here", self.paragraphs(server.office_source(path, "docx", "auto", d)[0]))
            self.assertNotIn("moved away", self.paragraphs(server.office_source(path, "docx", "native", d)[0]))
            server.office_source(path, "docx", "pdf", d)
            self.assertEqual(sent, [("accepted", "pdf")])
            self.assertNotIn("moved away", self.paragraphs(server.office_source(path, "doc", "auto", d)[0]))
            with mock.patch.object(server, "office_drawings", return_value=(True, "drawn")):
                server.office_source(path, "doc", "auto", d)
            self.assertEqual(sent[-1], ("accepted", "pdf"))


class OlderTest(unittest.TestCase):
    """What LibreOffice would give back as text: bytes, or a mail."""

    def older(self, data: bytes, name: str = "a.doc") -> pathlib.Path:
        path = pathlib.Path(tempfile.mkdtemp(dir=self.tmp)) / name
        path.write_bytes(data)
        return server.older_document(path, name, name.rsplit(".", 1)[-1])

    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.tmp = folder.name

    def test_a_file_cut_short(self):
        # A header, the table of sectors in the first, four more in use.
        top = bytearray(server.OLE_MAGIC.ljust(512, b"\xff"))
        top[30:32], top[44:48], top[76:80] = b"\x09\0", b"\1\0\0\0", bytes(4)
        table = b"\xfd\xff\xff\xff" + b"".join(n.to_bytes(4, "little") for n in (2, 3, 4)) + b"\xfe\xff\xff\xff"
        whole = bytes(top) + table.ljust(512, b"\xff") + b"x" * 4 * 512
        self.assertEqual(self.older(whole).name, "a.doc")
        self.assertEqual(self.older(whole[:-100]).name, "a.doc")  # the last sector may end early
        for n in (2 * 512, 1000, 2500):
            for name in ("a.doc", "a.xls", "a.ppt"):
                with self.assertRaisesRegex(server.ConvertError, f"{name}: the document is damaged or cut short"):
                    self.older(whole[:n], name)

    def test_no_document_at_all(self):
        noise = bytes((i * 73 + i // 7) % 256 for i in range(5000))
        with self.assertRaisesRegex(server.ConvertError, "a.xls: not a xls, whatever its name says"):
            self.older(noise, "a.xls")
        for data in (b"{\\rtf1 hello}", b"PK\x03\x04" + noise, b"\xdb\xa5" + noise, b"Item;Pieces\r\nBolts;3\r\n", "Però".encode("utf-16")):
            self.assertEqual(self.older(data).name, "a.doc")

    def test_a_web_page_under_a_word_name(self):
        page = b"<html><head><meta charset=utf-8></head><body><h1>Offer</h1></body></html>"
        for data in (page, b"\xef\xbb\xbf<!-- made by --> <!DOCTYPE html>" + page, b"<?xml version='1.0'?>\n" + page):
            got = self.older(data)
            self.assertEqual((got.name, got.read_bytes()), ("page.html", data))
        # LibreOffice reads a page named .xls as a sheet, as Excel does.
        self.assertEqual(self.older(page, "a.xls").name, "a.xls")

    def test_a_page_in_the_format_of_a_mail(self):
        mail = ("Date: Mon, 7 Dec 2026 10:00:00 +0100\r\nSubject: Exported\r\n From Wiki\r\nMIME-Version: 1.0\r\n"
                'Content-Type: multipart/related; boundary="b"\r\n\r\n--b\r\nContent-Type: text/html; charset=windows-1252\r\n'
                "Content-Transfer-Encoding: quoted-printable\r\n\r\n<html><h1>Perch=E9</h1></html>\r\n--b--\r\n")
        for name in ("a.doc", "a.xls"):
            got = self.older(mail.encode(), name)
            self.assertEqual((got.name, got.read_bytes().strip()), ("page.html", "<html><h1>Perché</h1></html>".encode()))

    def test_headers_without_end(self):
        t = time.monotonic()
        self.older(b"a:\r\n" * 2000)
        self.older(b"<!-- -->" * 2000)
        self.assertLess(time.monotonic() - t, 1)

    def test_the_tool_reads_the_page(self):
        c = Converter()
        # A doc is taken where LibreOffice is, which the tests go without.
        with mock.patch.dict(server.KINDS, {"doc": "application/msword"}):
            reason("a.doc", b"<html><h1>Offer</h1></html>", c)
        self.assertEqual(pathlib.Path(c.source).name, "page.html")


class NameTest(unittest.TestCase):
    def test_a_name_as_long_as_a_files_can_be(self):
        # LibreOffice's copy, a .docx, would have one byte too many.
        def run_office(cmd):
            made = pathlib.Path(cmd[cmd.index("--outdir") + 1]) / (pathlib.Path(cmd[-1]).stem + ".docx")
            made.write_bytes(pathlib.Path(cmd[-1]).read_bytes())
            return SimpleNamespace(returncode=0, stdout="", stderr="")

        with tempfile.TemporaryDirectory() as into, mock.patch.object(server, "SOFFICE", "/usr/bin/soffice"), mock.patch.object(server, "run_office", run_office):
            path = pathlib.Path(into) / ("è" * 125 + "a.doc")
            path.write_bytes(b"text")
            for target in ("docx", "docx"):  # twice: a document drawn over goes on to PDF
                self.assertEqual(server.office_convert(path, into, target).read_bytes(), b"text")


class LeaveTest(unittest.TestCase):
    """Who asked goes away: the document at work, or waiting, ends."""

    def call(self, converter, name="a.pdf", data=None, leave=lambda: True):
        async def is_disconnected():
            return leave()

        ctx = SimpleNamespace(request=SimpleNamespace(is_disconnected=is_disconnected))
        args = {"file": {"name": name, "data": base64.b64encode(data or pdf(["one"])).decode()}}
        t = time.monotonic()
        with mock.patch.object(server, "converter", converter):
            r = asyncio.run(server.on_call_tool(ctx, SimpleNamespace(name="convert", arguments=args)))
        self.assertTrue(r.is_error)
        self.assertLess(time.monotonic() - t, 15)
        self.assertEqual(server._slots.value, server.WORKERS)
        return r.content[0].text

    def test_docling_stops_at_the_page_it_is_at(self):
        options = SimpleNamespace(document_timeout=None)

        class Slow(Converter):
            format_to_options = {"pdf": SimpleNamespace(pipeline_options=options)}
            initialized_pipelines = {"before": 1}

            def convert(self, source, **kw):
                self.initialized_pipelines["meanwhile"] = 2
                for _ in range(300):  # the pages, as docling waits for them
                    if options.document_timeout is not None:
                        break
                    time.sleep(0.1)
                return super().convert(source, **kw)

        c = Slow()
        self.assertIn("went away", self.call(c))
        self.assertIsNone(options.document_timeout)
        self.assertEqual(c.initialized_pipelines, {"before": 1})

    def test_a_document_that_waits_does_not_start(self):
        c = Converter()

        async def taken():
            async with server._slots:
                return await server.while_asked(SimpleNamespace(is_disconnected=self.gone), server.call_tool, "convert",
                                                {"file": {"name": "a.pdf", "data": base64.b64encode(pdf(["one"])).decode()}})

        with mock.patch.object(server, "converter", c), self.assertRaisesRegex(server.ConvertError, "went away"):
            asyncio.run(taken())
        self.assertFalse(hasattr(c, "asked"))

    async def gone(self) -> bool:
        return True

    def test_libreoffice_is_stopped(self):
        with tempfile.TemporaryDirectory() as d:
            soffice, pid = pathlib.Path(d) / "soffice", pathlib.Path(d) / "pid"
            soffice.write_text(f"#!/bin/sh\necho $$ >{pid}\nexec sleep 60\n")
            soffice.chmod(0o755)
            with mock.patch.object(server, "SOFFICE", str(soffice)), mock.patch.object(server, "PRLIMIT", None), mock.patch.dict(server.KINDS, {"rtf": "application/rtf"}):
                self.assertIn("went away", self.call(Converter(), "a.rtf", b"{\\rtf1 one}", pid.exists))
            self.assertFalse((pathlib.Path("/proc") / pid.read_text().strip()).exists())

    def test_who_waits_gets_the_reason(self):
        self.assertEqual(self.call(Converter(), data=b"nothing", leave=lambda: False), "a.pdf: not a PDF, whatever its name says")


class WorkbookTest(unittest.TestCase):
    """A workbook a program wrote, its formulas without what they give."""

    def workbook(self, cells: str) -> bytes:
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, "w") as z:
            z.writestr("xl/worksheets/sheet1.xml", f"<worksheet><sheetData><row>{cells}</row></sheetData></worksheet>")
        return buf.getvalue()

    def read(self, data: bytes, **patch) -> tuple[list, bytes]:
        """What LibreOffice was asked, and what docling was given."""
        asked, c = [], Converter()

        def office_convert(path, into, target):
            asked.append((path.name, target))
            made = pathlib.Path(into) / "counted.xlsx"
            made.write_bytes(b"counted")
            return made

        given = []

        def convert(source, **kw):
            given.append(pathlib.Path(source).read_bytes())
            return Converter.convert(c, source, **kw)

        c.convert = convert
        with mock.patch.object(server, "SOFFICE", "/usr/bin/soffice"), mock.patch.object(server, "office_convert", patch.get("office_convert", office_convert)):
            reason("sums.xlsx", data, c)
        return asked, given[0]

    def test_formulas_without_values_are_counted(self):
        for cell in ('<c r="B4"><f>SUM(B2:B3)</f><v></v></c>', '<c r="B4" s="1"><f>SUM(B2:B3)</f><v/></c>', '<c r="B4"><f>B2</f></c>', '<c r="B4"><f t="shared" si="0"/></c>'):
            self.assertEqual(self.read(self.workbook('<c r="A1"><v>1</v></c>' + cell)), ([("sums.xlsx", "xlsx")], b"counted"), cell)

    def test_any_other_workbook_goes_as_it_is(self):
        for cell in ('<c r="B4"><f>SUM(B2:B3)</f><v>7</v></c>', '<c r="B4" t="str"><f>IF(A1="","",1)</f><v></v></c>', '<c r="B4" s="3"/><c r="B5"><v>2</v></c>'):
            data = self.workbook(cell)
            self.assertEqual(self.read(data), ([], data), cell)

    def test_libreoffice_fails(self):
        data = self.workbook('<c r="B4"><f>B2</f></c>')
        self.assertEqual(self.read(data, office_convert=mock.Mock(side_effect=server.ConvertError("no")))[1], data)


if __name__ == "__main__":
    unittest.main()
