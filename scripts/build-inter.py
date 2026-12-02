"""Builds the bundled Inter from upstream Inter 4.001 (developer tool; needs fontTools and brotli).

    python scripts/build-inter.py <folder with upstream InterVariable.ttf, Inter-Regular.ttf, Inter-SemiBold.ttf>

The folder may be the unzipped release (https://github.com/rsms/inter/releases/tag/v4.001),
whose static files sit in extras/ttf. Writes assets/fonts/InterVariable.ttf, Inter-Regular.ttf
and Inter-SemiBold.ttf, and the web remote's internal/control/webui/Inter-*.woff2:

- cv11 (single-storey a), ss03 (round quotes and commas), cv06 (simplified u), ss02
  (disambiguation) and tnum (tabular digits) frozen into the default glyphs, so no app needs
  feature code (GDI cannot switch features); pnum still gives proportional digits;
- wght limited to 400:800 (the heaviest weight an app draws is GNOME's 800), opsz kept;
- every character upstream covers kept (Latin, Greek, Cyrillic, symbols and the rest); only
  the features no app uses and the glyphs they alone reach are dropped;
- renamed "Inter PD", so no app resolves an installed upstream Inter by its name.

The static Regular and SemiBold are upstream's (the variable file's instances at wght 400 and
600, opsz 14, with their hinting, which GDI uses at small sizes) through the same steps.
"""

import hashlib
import io
import pathlib
import sys

from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer

ROOT = pathlib.Path(__file__).resolve().parent.parent
FAMILY, PS = "Inter PD", "InterPD"
FROZEN = ("cv11", "ss03", "cv06", "ss02", "tnum")
WEIGHTS = (400, 800)
KEPT_FEATURES = ["kern", "mark", "mkmk", "ccmp", "calt", "locl", "case", "frac", "numr", "dnom", "sups", "pnum", "rvrn"]

# Upstream 4.001's files.
SHA256 = {
    "InterVariable.ttf": "4989b125924991b90d05b2d16e0e388c48f7d5bb8b30539bbf9c755278d0ccaf",
    "Inter-Regular.ttf": "40d692fce188e4471e2b3cba937be967878f631ad3ebbbdcd587687c7ebe0c82",
    "Inter-SemiBold.ttf": "78a843fade9d4612a5567302fb595b56976eb5fcebf4fea5a5912d638bafcde3",
}


def upstream(folder: pathlib.Path, name: str) -> pathlib.Path:
    for p in (folder / name, folder / "extras" / "ttf" / name):
        if p.exists():
            if hashlib.sha256(p.read_bytes()).hexdigest() != SHA256[name]:
                sys.exit(f"{p} is not upstream Inter 4.001's {name}")
            return p
    sys.exit(f"{name} not found in {folder}")


def freeze(font: TTFont) -> None:
    """Maps each character to the glyph the frozen features would put in its place."""
    gsub = font["GSUB"].table
    lookups = sorted({i for fr in gsub.FeatureList.FeatureRecord if fr.FeatureTag in FROZEN
                      for i in fr.Feature.LookupListIndex})
    for table in font["cmap"].tables:
        if not table.isUnicode():
            continue
        for i in lookups:
            for st in gsub.LookupList.Lookup[i].SubTable:
                m = st.mapping
                table.cmap = {cp: m.get(g, g) for cp, g in table.cmap.items()}


def cut(font: TTFont, hinting: bool) -> None:
    o = subset.Options()
    o.layout_features = KEPT_FEATURES
    o.name_IDs, o.name_languages, o.name_legacy = ["*"], ["*"], True
    o.hinting = hinting
    o.notdef_outline = True
    o.glyph_names = False
    s = subset.Subsetter(o)
    s.populate(unicodes=set(font.getBestCmap()))
    s.subset(font)


def rename(font: TTFont, style: str, weight_family: str | None = None) -> None:
    """Family "Inter PD"; a static weight other than Regular keeps upstream's style linking
    (family "Inter PD SemiBold", style Regular, typographic family and style beside them)."""
    name = font["name"]
    full = f"{FAMILY} {style}"
    ps = f"{PS}-{style.replace(' ', '')}"
    for nid in (1, 2, 3, 4, 6, 16, 17, 21, 22, 25):
        name.removeNames(nameID=nid)
    name.setName(weight_family or FAMILY, 1, 3, 1, 0x409)
    name.setName("Regular", 2, 3, 1, 0x409)
    name.setName(f"4.001;{ps}", 3, 3, 1, 0x409)
    name.setName(full, 4, 3, 1, 0x409)
    name.setName(ps, 6, 3, 1, 0x409)
    if weight_family:
        name.setName(FAMILY, 16, 3, 1, 0x409)
        name.setName(style, 17, 3, 1, 0x409)
    if "fvar" in font:
        name.setName(PS, 25, 3, 1, 0x409)
        for inst in font["fvar"].instances:
            sub = name.getDebugName(inst.subfamilyNameID)
            if inst.postscriptNameID != 0xFFFF:
                name.setName(f"{PS}-{sub.replace(' ', '')}", inst.postscriptNameID, 3, 1, 0x409)


def main() -> None:
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    folder = pathlib.Path(sys.argv[1])
    fonts = ROOT / "assets" / "fonts"

    v = TTFont(upstream(folder, "InterVariable.ttf"))
    freeze(v)
    v = instancer.instantiateVariableFont(v, {"wght": WEIGHTS})
    buf = io.BytesIO()  # the subsetter needs every table read, which a reload does
    v.save(buf)
    v = TTFont(buf, lazy=False)
    cut(v, hinting=False)
    rename(v, "Regular")
    v.save(fonts / "InterVariable.ttf")

    for file, style, family in (("Inter-Regular.ttf", "Regular", None), ("Inter-SemiBold.ttf", "SemiBold", f"{FAMILY} SemiBold")):
        for web in (False, True):
            f = TTFont(upstream(folder, file))
            freeze(f)
            cut(f, hinting=not web)
            rename(f, style, family)
            if web:
                f.flavor = "woff2"
                f.save(ROOT / "internal" / "control" / "webui" / file.replace(".ttf", ".woff2"))
            else:
                f.save(fonts / file)


if __name__ == "__main__":
    main()
