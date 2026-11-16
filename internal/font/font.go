// Package font rasterises a line of text with FreeType so the world can show
// real Chinese sign text without shipping a font or texture asset.
package font

/*
#cgo pkg-config: freetype2
#include <stdlib.h>
#include <stdio.h>
#include <ft2build.h>
#include FT_FREETYPE_H

static FT_Library g_lib;
static int g_inited = 0;

static unsigned long govr_utf8_next(const unsigned char **pp) {
	const unsigned char *p = *pp;
	unsigned long cp;
	if (p[0] < 0x80) { cp = p[0]; *pp = p + 1; return cp; }
	if ((p[0] & 0xe0) == 0xc0) { cp = ((p[0] & 0x1f) << 6) | (p[1] & 0x3f); *pp = p + 2; return cp; }
	if ((p[0] & 0xf0) == 0xe0) {
		cp = ((p[0] & 0x0f) << 12) | ((p[1] & 0x3f) << 6) | (p[2] & 0x3f); *pp = p + 3; return cp;
	}
	cp = ((p[0] & 0x07) << 18) | ((p[1] & 0x3f) << 12) | ((p[2] & 0x3f) << 6) | (p[3] & 0x3f);
	*pp = p + 4;
	return cp;
}

int govr_font_line(const char *path, const char *text, int px,
                   unsigned char **out, int *ow, int *oh, char *err, int errlen) {
	if (err != NULL && errlen > 0) err[0] = '\0';
	if (!g_inited) {
		if (FT_Init_FreeType(&g_lib)) {
			snprintf(err, (size_t)errlen, "FT_Init_FreeType failed");
			return 0;
		}
		g_inited = 1;
	}
	FT_Face face;
	if (FT_New_Face(g_lib, path, 0, &face)) {
		snprintf(err, (size_t)errlen, "cannot open font %s", path);
		return 0;
	}
	if (FT_Set_Pixel_Sizes(face, 0, (FT_UInt)px)) {
		FT_Done_Face(face);
		snprintf(err, (size_t)errlen, "FT_Set_Pixel_Sizes failed");
		return 0;
	}

	int ascent = (int)(face->size->metrics.ascender >> 6);
	int descent = (int)(-(face->size->metrics.descender >> 6));
	if (ascent <= 0) ascent = px;
	if (descent < 0) descent = 0;

	int width = 0;
	for (const unsigned char *p = (const unsigned char *)text; *p; ) {
		unsigned long cp = govr_utf8_next(&p);
		if (FT_Load_Char(face, cp, FT_LOAD_DEFAULT)) continue;
		width += (int)(face->glyph->advance.x >> 6);
	}
	int height = ascent + descent;
	if (width <= 0 || height <= 0) {
		FT_Done_Face(face);
		snprintf(err, (size_t)errlen, "empty text");
		return 0;
	}

	unsigned char *mask = (unsigned char *)calloc((size_t)(width * height), 1);
	if (mask == NULL) {
		FT_Done_Face(face);
		return 0;
	}

	int pen = 0;
	for (const unsigned char *p = (const unsigned char *)text; *p; ) {
		unsigned long cp = govr_utf8_next(&p);
		if (FT_Load_Char(face, cp, FT_LOAD_RENDER)) continue;
		FT_GlyphSlot g = face->glyph;
		int gx = pen + g->bitmap_left;
		int gy = ascent - g->bitmap_top;
		for (unsigned int row = 0; row < g->bitmap.rows; row++) {
			int y = gy + (int)row;
			if (y < 0 || y >= height) continue;
			for (unsigned int col = 0; col < g->bitmap.width; col++) {
				int x = gx + (int)col;
				if (x < 0 || x >= width) continue;
				unsigned char v = g->bitmap.buffer[row * g->bitmap.pitch + col];
				unsigned char *dst = &mask[y * width + x];
				if (v > *dst) *dst = v;
			}
		}
		pen += (int)(g->advance.x >> 6);
	}
	FT_Done_Face(face);
	*out = mask;
	*ow = width;
	*oh = height;
	return 1;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// Line is a rasterised line of text: an 8-bit coverage mask, row major.
type Line struct {
	W, H int
	Mask []byte
}

// RenderLine rasterises one line of UTF-8 text at the given pixel height.
func RenderLine(path, text string, px int) (Line, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	ctext := C.CString(text)
	defer C.free(unsafe.Pointer(ctext))
	buf := C.malloc(256)
	defer C.free(buf)

	var out *C.uchar
	var w, h C.int
	if C.govr_font_line(cpath, ctext, C.int(px), &out, &w, &h, (*C.char)(buf), 255) != 1 {
		return Line{}, fmt.Errorf("%s", C.GoString((*C.char)(buf)))
	}
	defer C.free(unsafe.Pointer(out))
	return Line{W: int(w), H: int(h), Mask: C.GoBytes(unsafe.Pointer(out), w*h)}, nil
}
