"""Tests of documents.py, the same in the docling and docling-rs plugins as the
file they test: python -m unittest test_documents (scripts/test.sh runs
them). They need docling-core and lxml, not a reader."""

import io
import os
import pathlib
import re
import sys
import tempfile
import unittest
import unittest.mock as mock
import zipfile

from PIL import Image

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import documents  # noqa: E402

from docling_core.types.doc import (  # noqa: E402
    BoundingBox,
    ContentLayer,
    DocItemLabel,
    DoclingDocument,
    GroupLabel,
    ProvenanceItem,
    Size,
)


def on(page: int) -> ProvenanceItem:
    return ProvenanceItem(page_no=page, bbox=BoundingBox(l=0, t=0, r=9, b=9), charspan=(0, 1))


def paged(*texts: str) -> DoclingDocument:
    """A document with a text on each page, none where it is empty."""
    doc = DoclingDocument(name="paged")
    for n, text in enumerate(texts, 1):
        doc.add_page(page_no=n, size=Size(width=600, height=800))
        if text:
            doc.add_text(DocItemLabel.TEXT, text, prov=on(n))
    return doc


class LeftOutTest(unittest.TestCase):
    def test_nothing(self):
        self.assertEqual(documents.left_out(paged("Prune in March")), [])
        self.assertEqual(documents.lost_pages(paged("one", "two"), 2), [])
        self.assertEqual(documents.lost_pictures(0), [])

    def test_hidden_sheets(self):
        doc = DoclingDocument(name="prices")
        for name, layer in (("Prices", ContentLayer.BODY), ("Costs", ContentLayer.INVISIBLE), ("A" * 40, ContentLayer.INVISIBLE), ("Empty", ContentLayer.INVISIBLE)):
            sheet = doc.add_group(label=GroupLabel.SHEET, name=f"sheet: {name}", content_layer=layer)
            if name != "Empty":
                doc.add_text(DocItemLabel.TEXT, "12", parent=sheet, content_layer=layer)
        self.assertEqual(documents.left_out(doc), [f"left out: 2 hidden sheets (Costs, {'A' * 29}…)"])
        for n in range(5):
            sheet = doc.add_group(label=GroupLabel.SHEET, name=f"sheet: S{n}", content_layer=ContentLayer.INVISIBLE)
            doc.add_text(DocItemLabel.TEXT, "12", parent=sheet, content_layer=ContentLayer.INVISIBLE)
        self.assertRegex(documents.left_out(doc)[0], r"^left out: 7 hidden sheets \(Costs, .*, S0, S1 and 3 more\)$")

    def test_hidden_slides_and_text(self):
        doc = paged("shown", "", "shown too")
        doc.add_text(DocItemLabel.TEXT, "of a hidden slide", prov=on(2), content_layer=ContentLayer.INVISIBLE)
        doc.add_text(DocItemLabel.TEXT, "of a hidden shape", prov=on(3), content_layer=ContentLayer.INVISIBLE)
        self.assertEqual(documents.left_out(doc), ["left out: 1 hidden slide (2)", "left out: 1 hidden text"])

    def test_comments(self):
        doc = paged("commented")
        for n in range(2):
            group = doc.add_group(label=GroupLabel.COMMENT_SECTION, name=f"comment-{n}", content_layer=ContentLayer.NOTES)
            doc.add_text(DocItemLabel.TEXT, "is it so?", parent=group, content_layer=ContentLayer.NOTES)
        self.assertEqual(documents.left_out(doc), ["left out: 2 comments"])

    def test_pages(self):
        doc = paged("one", "two", "", "four", "")
        self.assertEqual(documents.lost_pages(doc, 7, failed={2}),
                         ["left out: pages 2, 6-7, which could not be read", "nothing found on pages 3, 5: blank, or not readable"])
        self.assertEqual(documents.lost_pages(paged(""), 1, ocr=False), ["nothing found on page 1: blank, or not readable without ocr, which is off"])
        many = documents.lost_pages(paged("one"), 100, failed=())[0]
        self.assertEqual(many, "left out: pages 2-100, which could not be read")
        odd = documents.lost_pages(paged(*("" if n % 2 else "x" for n in range(60))), 60)[0]
        self.assertEqual(odd, "nothing found on pages 2, 4, 6, 8, 10, 12, 14, 16, 18, 20 and 20 more: blank, or not readable")

    def test_few_and_short(self):
        self.assertEqual(documents.bounded(["a", "b"]), ["a", "b"])
        said = documents.bounded([str(n) * 300 for n in range(9)] + ["x", "y", "z"])
        self.assertEqual((len(said), len(said[0]), said[-1]), (documents.WARNINGS_MAX, documents.WARNING_CHARS, "and 3 more"))


# Word's notes ---------------------------------------------------------------

W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
KIND = "application/vnd.openxmlformats-officedocument.wordprocessingml."


def note(id_: int, *paragraphs: str, kind="footnote") -> str:
    own = f'<w:r><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:{kind}Ref/></w:r>'
    ps = "".join(f"<w:p>{own if n == 0 else ''}<w:r><w:t>{text}</w:t></w:r></w:p>" for n, text in enumerate(paragraphs))
    return f'<w:{kind} w:id="{id_}">{ps}</w:{kind}>'


def call(id_: int, kind="footnote", more="") -> str:
    return f'<w:r><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:{kind}Reference w:id="{id_}"{more}/></w:r>'


def docx(body: str, footnotes: str = "", endnotes: str = "") -> bytes:
    """A Word document with notes, as Word writes them."""
    parts = {kind: xml for kind, xml in (("footnote", footnotes), ("endnote", endnotes)) if xml}
    kinds = [("document.xml", "document.main+xml")] + [(f"{k}s.xml", f"{k}s+xml") for k in parts]
    rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as z:
        z.writestr("[Content_Types].xml", '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
                   '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
                   + "".join(f'<Override PartName="/word/{n}" ContentType="{KIND}{k}"/>' for n, k in kinds) + "</Types>")
        rels = '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">%s</Relationships>'
        z.writestr("_rels/.rels", rels % f'<Relationship Id="r1" Type="{rel}/officeDocument" Target="word/document.xml"/>')
        z.writestr("word/_rels/document.xml.rels", rels % "".join(
            f'<Relationship Id="n{i}" Type="{rel}/{k}s" Target="{k}s.xml"/>' for i, k in enumerate(parts)))
        z.writestr("word/document.xml", f'<w:document xmlns:w="{W}"><w:body>{body}</w:body></w:document>')
        for k, xml in parts.items():
            line = f'<w:{k} w:type="separator" w:id="-1"><w:p><w:r><w:separator/></w:r></w:p></w:{k}>'
            z.writestr(f"word/{k}s.xml", f'<w:{k}s xmlns:w="{W}">{line}{xml}</w:{k}s>')
    return buf.getvalue()


# Two footnotes called in the reverse of their order in the file, one of two
# paragraphs; a deleted call and the note it leaves; an endnote with a mark
# of its own.
NOTES = docx(
    "<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>Hedge</w:t></w:r>" + call(3) + "<w:r><w:t> is cut in March.</w:t></w:r>" + call(2)
    + '<w:del w:id="9" w:author="x">' + call(4) + "</w:del></w:p>"
    '<w:p><w:r><w:t>Feed it.</w:t></w:r><w:r><w:endnoteReference w:id="2" w:customMarkFollows="1"/><w:t>*</w:t></w:r></w:p>',
    note(2, "Not in a frost.") + note(3, "Any hedge.", "Of 2_3 years.") + note(4, "Of what was deleted."),
    note(2, "With compost.", kind="endnote"),
)


def kind_of_main(data: bytes, kind: str, **parts: str) -> bytes:
    """A Word document under another kind, with some parts more."""
    buf = io.BytesIO()
    with zipfile.ZipFile(io.BytesIO(data)) as z, zipfile.ZipFile(buf, "w") as out:
        for name in z.namelist():
            text = z.read(name).decode()
            if name == "[Content_Types].xml":
                text = text.replace(documents.WORD_MAIN[0], kind)
                if parts:
                    text = text.replace("</Types>", '<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/>'
                                        '<Override PartName="/word/vbaData.xml" ContentType="application/vnd.ms-word.vbaData+xml"/></Types>')
            if name == "word/_rels/document.xml.rels" and parts:
                text = text.replace("</Relationships>", '<Relationship Id="v" Type="http://schemas.microsoft.com/office/2006/relationships/vbaProject" '
                                    'Target="vbaProject.bin"/></Relationships>')
            out.writestr(name, text)
        for name, text in parts.items():
            out.writestr(name, text)
    return buf.getvalue()


def with_macros(data: bytes) -> bytes:
    return kind_of_main(data, documents.WORD_MAIN[1], **{
        "word/vbaProject.bin": "MACRO", "word/vbaData.xml": "<MACRO/>",
        "word/_rels/vbaProject.bin.rels": '<Relationships><Relationship Id="d" Type="http://schemas.microsoft.com/office/2006/relationships/wordVbaData" Target="vbaData.xml"/></Relationships>',
    })


class NotesTest(unittest.TestCase):
    def mark(self, data: bytes) -> tuple[bool, str, str, str]:
        """Whether it was marked, and the text of its parts, a mark as {1}."""
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "a.docx"
            path.write_bytes(data)
            made = documents.mark_notes(path, tmp)
            texts = []
            with zipfile.ZipFile(made) as z:
                for name in ("document", "footnotes", "endnotes"):
                    xml = z.read(f"word/{name}.xml") if f"word/{name}.xml" in z.namelist() else b"<a/>"
                    text = "".join(documents._xml(xml).itertext(f"{{{W}}}t"))
                    texts.append(documents._MARK.sub(r"{\1}", text))
            return made != path, *texts

    def test_marked_where_they_are_called(self):
        self.assertEqual(self.mark(NOTES), (
            True, "Hedge{1} is cut in March.{2}Feed it.{e1}",
            "{2}Not in a frost.{1}Any hedge.{1}Of 2_3 years.", "{e1}With compost.",
        ))

    def test_a_mark_goes_with_its_word(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "a.docx"
            path.write_bytes(NOTES)
            with zipfile.ZipFile(documents.mark_notes(path, tmp)) as z:
                runs = documents._xml(z.read("word/document.xml")).findall(f".//{{{W}}}r")
        self.assertIsNotNone(runs[1].find(f"{{{W}}}rPr/{{{W}}}b"))
        self.assertIsNone(runs[3].find(f"{{{W}}}rPr"))

    def test_any_other_document_goes_as_it_is(self):
        self.assertFalse(self.mark(docx("<w:p/>"))[0])
        self.assertFalse(self.mark(docx("<w:p/>", footnotes=" "))[0])
        with mock.patch.object(documents, "WORD_XML_MAX", 50):
            self.assertFalse(self.mark(NOTES)[0])

    def test_not_a_document(self):
        with tempfile.TemporaryDirectory() as tmp, self.assertLogs("gosidian-documents", "WARNING"):
            path = pathlib.Path(tmp) / "a.docx"
            path.write_bytes(b"PK and no more")
            self.assertEqual(documents.mark_notes(path, tmp), path)

    def test_placed(self):
        m = documents._mark
        md = f"# Hedge {m('1')}\n\nCut {m('2')} it. {m('3')}\n\n- {m('e1')} fed\n\n| a{m('1')} | {m('e1')} |\n"
        got, said = documents.place_notes(md, {"1": ["One.", "And more."], "2": ["Two."], "e1": ["End."]}, [])
        self.assertEqual(got, "# Hedge[^1]\n\nCut[^2] it.\n\n- [^e1] fed\n\n| a[^1] | [^e1] |\n\n"
                              "[^1]: One.\n\n    And more.\n\n[^2]: Two.\n\n[^e1]: End.\n")
        self.assertEqual(said, [])
        self.assertEqual(documents.unmarked(f"Hedge {m('1')}"), "Hedge")

    def test_without_a_place(self):
        got, said = documents.place_notes("Cut it.\n", {}, [["One."], ["Two."]])
        self.assertEqual(got, "Cut it.\n\n[^1] [^2]\n\n[^1]: One.\n\n[^2]: Two.\n")
        self.assertEqual(said, ["2 footnotes or endnotes called at the end of the text: their places are not known"])
        self.assertEqual(documents.place_notes("Cut it.\n", {}, []), ("Cut it.\n", []))

    def test_taken(self):
        doc = DoclingDocument(name="a")
        far = ContentLayer.FURNITURE
        m = documents._mark
        doc.add_text(DocItemLabel.FOOTNOTE, f"{m('1')}1. A_b <c> {m('1')}# And more", content_layer=far)
        links = doc.add_inline_group(content_layer=far)
        doc.add_text(DocItemLabel.FOOTNOTE, f"{m('2')}See ", parent=links, content_layer=far)
        doc.add_text(DocItemLabel.FOOTNOTE, "the guide", parent=links, content_layer=far, hyperlink="https://example.com/a(b)")
        doc.add_text(DocItemLabel.FOOTNOTE, " and no more.", parent=links, content_layer=far)
        doc.add_text(DocItemLabel.FOOTNOTE, "Of a page", content_layer=ContentLayer.BODY)
        doc.add_text(DocItemLabel.FOOTNOTE, "No mark", content_layer=far)
        doc.add_text(DocItemLabel.FOOTNOTE, m("3"), content_layer=far)
        self.assertEqual(documents.take_notes(doc), (
            {"1": ["1\\. A\\_b &lt;c&gt;", "\\# And more"], "2": ["See [the guide](https://example.com/a%28b%29) and no more."]},
            [["No mark"]],
        ))


class PlainTest(unittest.TestCase):
    """A Word document with macros, or a template, as a plain docx."""

    def made(self, data: bytes, name="a.docm"):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / name
            path.write_bytes(data)
            made = documents.plain_word(path, tmp)
            if made in (None, path):
                return made and "itself"
            with zipfile.ZipFile(made) as z:
                return made.name, {n: z.read(n).decode() for n in z.namelist()}

    def test_the_macros_go(self):
        name, parts = self.made(with_macros(NOTES))
        self.assertEqual(name, "a.docx")
        self.assertNotIn("MACRO", "".join(parts.values()))
        self.assertNotRegex("".join([*parts, *parts.values()]), "(?i)vba|macroEnabled")
        with zipfile.ZipFile(io.BytesIO(NOTES)) as z:
            self.assertEqual(set(parts), set(z.namelist()))
            self.assertEqual(parts["word/document.xml"], z.read("word/document.xml").decode())
            self.assertIn("footnotes.xml", parts["word/_rels/document.xml.rels"])

    def test_a_template(self):
        name, parts = self.made(kind_of_main(NOTES, documents.WORD_MAIN[2]), "a.dotx")
        self.assertIn(documents.WORD_MAIN[0], parts["[Content_Types].xml"])

    def test_any_other_file(self):
        self.assertEqual(self.made(NOTES, "a.docx"), "itself")
        self.assertIsNone(self.made(kind_of_main(NOTES, "application/x"), "a.docx"))
        with self.assertLogs("gosidian-documents", "WARNING"):
            self.assertIsNone(self.made(b"no zip"))


# Images as pages ------------------------------------------------------------

def tiff(*pages, **save) -> bytes:
    buf = io.BytesIO()
    pages[0].save(buf, "TIFF", save_all=True, append_images=pages[1:], **save)
    return buf.getvalue()


def boxes(pdf: bytes) -> list[tuple[int, int]]:
    """The size of each page of a PDF Pillow wrote, in points: it writes the
    pages before again with each new one, the last time as they are."""
    sizes = [tuple(round(float(x)) for x in m.split()[2:]) for m in re.findall(rb"/MediaBox \[([^\]]*)\]", pdf)]
    return sizes[-int(re.findall(rb"/Count (\d+)", pdf)[-1]):]


class ImagesTest(unittest.TestCase):
    def pages(self, data: bytes, first=200) -> tuple[int, bool]:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "a.tif"
            path.write_bytes(data)
            return documents.image_pages(path, "a.tif", first)

    def pdf(self, data: bytes, first: int) -> bytes:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "a.tif"
            path.write_bytes(data)
            return documents.image_pdf(path, "a.tif", tmp, first).read_bytes()

    def shade(self, img) -> int:
        return documents._page(img)[0].convert("L").getpixel((0, 0))

    def test_pages(self):
        three = tiff(*(Image.new(mode, (40, 60)) for mode in ("1", "L", "RGB")))
        self.assertEqual(self.pages(three), (3, False))
        self.assertEqual(self.pages(tiff(Image.new("L", (4, 6)), Image.new("F", (4, 6)))), (2, True))
        with mock.patch.object(documents, "IMAGE_MAX_PIXELS", 2000), self.assertRaisesRegex(documents.ConvertError, "a.tif: page 1 is 40 x 60 pixels"):
            self.pages(three)

    def test_damaged(self):
        with self.assertRaisesRegex(documents.ConvertError, "a.tif: not an image"):
            self.pages(b"no image")
        cut = tiff(Image.effect_noise((200, 200), 50))[:9000]
        with self.assertRaisesRegex(documents.ConvertError, "a.tif: (not an image|page 1 of the image is damaged)"):
            self.pages(cut)
            self.pdf(cut, 1)

    def test_a_page_as_large_as_the_file_says(self):
        self.assertEqual(boxes(self.pdf(tiff(Image.new("L", (1654, 2339)), dpi=(200, 200)), 1)), [(595, 842)])
        # Without a size, or with the 72 a program writes when it has none,
        # the longer side is an A4's.
        self.assertEqual(boxes(self.pdf(tiff(Image.new("1", (1000, 500)), Image.new("RGB", (500, 1000))), 2)), [(842, 421), (421, 842)])
        self.assertEqual(boxes(self.pdf(tiff(Image.new("L", (1000, 500)), Image.new("L", (9, 9)), dpi=(72, 72)), 1)), [(842, 421)])

    def test_the_shades(self):
        for mode, white, grey in (("I;16", 65535, 32768), ("I", 65535, 32768), ("F", 1.0, 0.5), ("F", 255.0, 128.0)):
            page = Image.new(mode, (2, 1), white)
            page.putpixel((0, 0), grey)
            self.assertAlmostEqual(self.shade(page), 128, delta=1, msg=mode)
        self.assertEqual(self.shade(Image.new("RGBA", (1, 1), (0, 0, 0, 0))), 255)
        self.assertEqual(documents._page(Image.new("CMYK", (1, 1)))[0].mode, "RGB")

    def test_turned_as_its_exif_says(self):
        img = Image.new("L", (300, 200))
        img.getexif()[0x0112] = 6
        img.info["dpi"] = (300, 150)
        page, dpi = documents._page(img)
        self.assertEqual((page.size, dpi), ((200, 300), (150.0, 300.0)))


if __name__ == "__main__":
    unittest.main()
