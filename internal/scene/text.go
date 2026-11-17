package scene

import (
	"log"
	"math"

	"govr/internal/font"
)

// Signs are small Minecraft-style boards on a post, planted beside a course.
// Their text is rasterised at startup with golang.org/x/image from a bundled
// glyph subset and then turned into flat quads, so no font or texture asset is
// needed at run time.

// signFontPaths are the system fallbacks, used if the bundled subset cannot be
// parsed.
var signFontPaths = []string{
	"/usr/share/fonts/adobe-source-han-sans/SourceHanSansCN-Regular.otf",
	"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
}

// signFontLogged keeps the "which face" log to a single line.
var signFontLogged bool

const signFontPx = 24

// addSign plants a signpost at (cx, baseY, cz). The board faces +Z rotated by
// yaw; lines are drawn top to bottom in the ink colour. The board itself shares
// the emissive batch with its lettering, so a sign that faces away from the sun
// is just as readable as one in full light.
func addSign(rock, glow *builder, cx, baseY, cz, yaw float32, lines []string) {
	addSignSized(rock, glow, cx, baseY, cz, yaw, 1.25, 0.72, lines)
}

// addSignSized is addSign with an explicit board size. The author credit uses a
// wider board so an e-mail address stays readable.
func addSignSized(rock, glow *builder, cx, baseY, cz, yaw, boardW, boardH float32, lines []string) {
	const boardT float32 = 0.09
	const postH float32 = 1.02
	boardCY := baseY + postH + boardH/2 - 0.04

	rock.box([3]float32{cx, baseY + postH/2, cz}, [3]float32{0.13, postH, 0.13}, yaw, levelColors.woodDark)
	glow.box([3]float32{cx, boardCY, cz}, [3]float32{boardW + 0.08, boardH + 0.08, boardT - 0.03}, yaw, levelColors.woodDark)
	glow.box([3]float32{cx, boardCY, cz}, [3]float32{boardW, boardH, boardT}, yaw, levelColors.wood)

	// Rasterise every line first so one scale fits them all.
	lines2 := make([]font.Line, 0, len(lines))
	maxW := 1
	for _, text := range lines {
		line, err := renderSignLine(text)
		if err != nil {
			log.Printf("sign %q: %v", text, err)
			return
		}
		lines2 = append(lines2, line)
		if line.W > maxW {
			maxW = line.W
		}
	}
	if len(lines2) == 0 {
		return
	}

	maxTextW, maxTextH := boardW-0.14, boardH-0.12
	if len(lines2) == 1 {
		// A single short line otherwise scales up until it fills the whole
		// board; keep it at a normal sign-text height instead.
		maxTextH = boardH * 0.42
	}
	scale := maxTextW / float32(maxW)
	total := float32(0)
	for _, l := range lines2 {
		total += float32(l.H) * scale
	}
	const lineGap float32 = 0.02
	total += lineGap * float32(len(lines2)-1)
	if total > maxTextH {
		scale *= maxTextH / total
	}

	y := float32(0)
	for _, l := range lines2 {
		y += float32(l.H) * scale
	}
	y /= 2 // top of the block
	for _, l := range lines2 {
		h := float32(l.H) * scale
		emitSignLine(glow, cx, boardCY+(y-h/2), cz, yaw, boardT/2+0.008, scale, l)
		y -= h + lineGap
	}
}

// renderSignLine rasterises one line: the bundled subset first, then the
// system CJK faces if the subset cannot be parsed.
func renderSignLine(text string) (font.Line, error) {
	var lastErr error
	if line, err := font.Render(font.Embedded(), text, signFontPx); err == nil {
		logSignFont("embedded subset")
		return line, nil
	} else {
		lastErr = err
	}
	for _, path := range signFontPaths {
		if line, err := font.RenderFile(path, text, signFontPx); err == nil {
			logSignFont(path)
			return line, nil
		} else {
			lastErr = err
		}
	}
	return font.Line{}, lastErr
}

// logSignFont keeps the "which face" log to a single line.
func logSignFont(face string) {
	if signFontLogged {
		return
	}
	signFontLogged = true
	log.Printf("sign font: %s", face)
}

// emitSignLine turns a coverage mask into merged quads: every horizontal run of
// lit pixels becomes one quad, which keeps a sign to a few hundred triangles.
func emitSignLine(b *builder, cx, cy, cz, yaw, zOff, scale float32, line font.Line) {
	w := float32(line.W) * scale
	h := float32(line.H) * scale
	x0 := -w / 2
	for row := 0; row < line.H; row++ {
		yTop := h/2 - float32(row)*scale
		yBot := yTop - scale
		for col := 0; col < line.W; col++ {
			if line.Mask[row*line.W+col] < 96 {
				continue
			}
			end := col
			for end+1 < line.W && line.Mask[row*line.W+end+1] >= 96 {
				end++
			}
			textQuad(b, cx, cy, cz, yaw, zOff,
				x0+float32(col)*scale, yBot,
				x0+float32(end+1)*scale, yTop)
			col = end
		}
	}
}

// textQuad emits one lit run of sign text, rotated by yaw and pushed out of the
// board face. Winding is counter-clockwise seen from the board's front.
func textQuad(b *builder, cx, cy, cz, yaw, zOff, x0, y0, x1, y1 float32) {
	at := func(x, y float32) [3]float32 {
		off := rotateY([3]float32{x, y, zOff}, yaw)
		return [3]float32{cx + off[0], cy + off[1], cz + off[2]}
	}
	b.quad(at(x0, y0), at(x1, y0), at(x1, y1), at(x0, y1), levelColors.ink)
}

// signYawTo turns a board whose front is +Z toward a target point.
func signYawTo(fromX, fromZ, toX, toZ float32) float32 {
	return float32(math.Atan2(float64(toX-fromX), float64(toZ-fromZ)))
}
