//go:build ignore

// Icon generator. Everything novadesk shows is drawn from one penguin on a
// 44-unit grid: novadesk.svg is the colour drawing with its eyes, the app
// tile from 64px up; novadesk-small.svg drops the eyes, for the small tiles
// and the header in internal/gui/assets/index.html. Tray and template icons
// are the penguin's black silhouette, novadesk-silhouette.svg, its belly cut
// out.
//
//	go run build/icon/gen.go tray internal/gui/tray.png     # 44px black template icon (macOS menu bar)
//	go run build/icon/gen.go tray-flap internal/gui/trayflap # its frames when clicked (a size after the folder for a bigger look)
//	go run build/icon/gen.go tray-linux internal/gui/traylinux # the Linux tray's bird, one PNG for each size a bar asks for
//	go run build/icon/gen.go app 64 internal/gui/icon.png   # app icon at a given size
//	go run build/icon/gen.go win 256 build/windows/icon-256.png # the Windows tile, filling its square
//	go run build/icon/gen.go win-ico internal/gui/icon-windows.ico # it at the tray's sizes, one .ico
//	go run build/icon/gen.go web 512 internal/gui/assets/icons/icon-512.png # black penguin on a near-white ground, for web's accent tint
//	make icons                                              # regenerates all of them plus novadesk.icns
package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

var (
	//go:embed novadesk.svg
	fullSVG string
	//go:embed novadesk-small.svg
	smallSVG string
	//go:embed novadesk-silhouette.svg
	silhouetteSVG string
)

func main() {
	var img image.Image
	switch {
	case len(os.Args) == 3 && os.Args[1] == "tray":
		img = tray()
	case len(os.Args) == 3 && os.Args[1] == "tray-flap":
		if err := trayFlap(os.Args[2], 44); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 4 && os.Args[1] == "tray-flap":
		n, _ := strconv.Atoi(os.Args[3])
		if err := trayFlap(os.Args[2], n); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 3 && os.Args[1] == "tray-linux":
		if err := trayLinux(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case len(os.Args) == 4 && os.Args[1] == "glyph":
		n, _ := strconv.Atoi(os.Args[2])
		img = glyph(n)
	case len(os.Args) == 4 && (os.Args[1] == "app" || os.Args[1] == "app-dark"):
		n, _ := strconv.Atoi(os.Args[2])
		img = app(n, os.Args[1] == "app-dark")
	case len(os.Args) == 4 && os.Args[1] == "win":
		n, _ := strconv.Atoi(os.Args[2])
		img = win(n)
	case len(os.Args) == 4 && os.Args[1] == "web":
		n, _ := strconv.Atoi(os.Args[2])
		img = web(n)
	case len(os.Args) == 3 && os.Args[1] == "win-ico":
		if err := winICO(os.Args[2], trayICOSizes); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	default:
		fmt.Fprintln(os.Stderr, "usage: gen.go tray <out.png> | gen.go app|app-dark|win <size> <out.png> | gen.go win-ico <out.ico>")
		os.Exit(2)
	}
	f, err := os.Create(os.Args[len(os.Args)-1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// trayK is the tray bird's size in its 22pt square: drawn to the edges it
// was a full 22pt wide, bigger than the menu bar's own glyphs (@SherlockYoYo:
// 感觉这只鸟有些大); at .8 it is about 18pt by 14pt, centred.
const trayK = 0.8

// tray draws the silhouette as a macOS template image (black + alpha),
// 22pt at 2x. Its belly is a ring 0.6 of a unit wide, half a pixel here
// and a quarter on a 1x screen, which draws it at 22px: hinted, the ring is
// a pixel at least (everyxlol on X: 喜鹊肚子那里的细线直接没了).
func tray() image.Image {
	const S = 44
	off := S / 2 * (1 - trayK)
	k := float64(S) * trayK / 44
	return black(S, hinted(S, k, off, off, macHint(S)))
}

// macHint is trayHint for the menu bar's bird, which moves up or down only:
// with its belly's right edge on a pixel edge too, the frame whose tail
// swings furthest is 37 columns wide, over the bar's 18pt (TestTrayIconSize).
// Its rim keeps the ring solid without it.
func macHint(n int) hint {
	h := trayHint(n)
	h.upright = true
	return h
}

// black is a coverage grid as a black glyph on transparency.
func black(n int, cov []float64) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, a := range cov {
		img.SetNRGBA(i%n, i/n, color.NRGBA{0, 0, 0, uint8(a*255 + 0.5)})
	}
	return img
}

// trayHint is how the bird is hinted on an n-pixel square: the rim round
// its belly and shoulder a pixel wide at least, a 32nd of the square from
// 64px; under 32px the tail's slits, thinner than a pixel there, filled,
// and the coverage pulled a fifth towards clear or solid, so the edges that
// are left read sharp rather than grey.
func trayHint(n int) hint {
	h := hint{rim: max(1, float64(n)/32)}
	if n < 32 {
		h.close, h.sharp = 0.5, 0.2
	}
	return h
}

// linuxTrayK is the bird's size in the Linux tray's square. A bar gives an
// icon its own padding, and at 16px every pixel of the bird counts, so it
// fills more of it than the Mac's (trayK).
const linuxTrayK = 0.9

// linuxTraySizes are the sizes of the Linux tray's bird: a
// StatusNotifierItem's IconPixmap holds them all, and the host takes the
// one it draws at: GNOME's AppIndicator 16px a scale (32 at 2x), XFCE's
// and KDE's panels their own size, 16 to 24 at 1x, waybar and Quickshell
// what the bar is set to. A size drawn for is pixel-hinted; a bar between
// them scales the next one down.
var linuxTraySizes = []int{16, 20, 22, 24, 32, 40, 44, 48, 64}

// trayLinux writes the Linux tray's bird at each of linuxTraySizes,
// bird-<n>.png, black on transparency: novadesk tints it to the bar.
func trayLinux(dir string) error {
	for _, n := range linuxTraySizes {
		k := float64(n) * linuxTrayK / 44
		off := float64(n) / 2 * (1 - linuxTrayK)
		f, err := os.Create(fmt.Sprintf("%s/bird-%d.png", dir, n))
		if err != nil {
			return err
		}
		err = png.Encode(f, black(n, hinted(n, k, off, off, trayHint(n))))
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// hint is how hinted fits the bird to the pixel grid, in pixels.
type hint struct {
	rim   float64 // the narrowest the rim round a hole may be
	close float64 // tail slits narrower than twice it are filled
	sharp float64 // coverage under it is clear, over 1-sharp solid
	// upright moves the bird up or down only, leaving the belly's right
	// edge where it falls
	upright bool
}

// hinted is coverage for the small bird, made legible at a small size: its
// bottom and (unless h.upright) the right of its belly moved onto pixel
// edges (at most half a pixel), the black rim round each hole widened to
// h.rim where it is thinner, measured in from the outline, and the tail's
// thin slits filled when h.close says so.
func hinted(n int, k, ox, oy float64, h hint) []float64 {
	bird := parse(silhouetteSVG)
	sx, oy := snapped(bird, k, ox, oy)
	if !h.upright {
		ox = sx
	}
	const ss = 8
	N := n * ss
	K := k * ss
	at := func(rings [][][2]float64) [][][2]float64 { return moved(rings, ox/k, oy/k) }
	m := rimmed(mask(at(bird), N, K), mask(at(bird[:1]), N, K), N, h.rim*ss)
	if h.close > 0 {
		m = closed(m, mask(at(parse(`d="`+clipTail+`"`)), N, K), N, h.close*ss)
	}
	cov := make([]float64, n*n)
	per := 1 / float64(ss*ss)
	for y := range N {
		for x := range N {
			if m[y*N+x] {
				cov[(y/ss)*n+x/ss] += per
			}
		}
	}
	if t := h.sharp; t > 0 {
		for i, a := range cov {
			cov[i] = math.Max(0, math.Min(1, (a-t)/(1-2*t)))
		}
	}
	return cov
}

// snapped moves the bird, scaled by k and drawn at (ox, oy), by under half
// a pixel each way so that its bottom and the right of its belly, the ring
// the eye follows, lie on pixel edges.
func snapped(bird [][][2]float64, k, ox, oy float64) (float64, float64) {
	bottom, right := 0.0, 0.0
	for _, p := range bird[0] {
		bottom = math.Max(bottom, p[1])
		if p[1] > 20 && p[1] < 34 { // the belly's height
			right = math.Max(right, p[0])
		}
	}
	return ox + math.Round(ox+right*k) - (ox + right*k), oy + math.Round(oy+bottom*k) - (oy + bottom*k)
}

// moved is rings shifted by (dx, dy).
func moved(rings [][][2]float64, dx, dy float64) [][][2]float64 {
	out := make([][][2]float64, len(rings))
	for i, r := range rings {
		out[i] = make([][2]float64, len(r))
		for j, p := range r {
			out[i][j] = [2]float64{p[0] + dx, p[1] + dy}
		}
	}
	return out
}

// rimmed is fill, an N×N grid of samples, with every sample inside the
// outline (outer) and within r samples of the outside filled too: a hole
// keeps a rim r wide at least, the hole giving way where it comes closer.
func rimmed(fill, outer []bool, N int, r float64) []bool {
	if r <= 0 {
		return fill
	}
	out := make([]bool, len(outer))
	for i, v := range outer {
		out[i] = !v
	}
	d := edt(out, N)
	m := append([]bool(nil), fill...)
	for i := range m {
		if outer[i] && d[i] <= r*r {
			m[i] = true
		}
	}
	return m
}

// closed fills the gaps of fill narrower than 2r inside where (a
// morphological closing, kept to where): the tail's slits.
func closed(fill, where []bool, N int, r float64) []bool {
	d := edt(fill, N)
	far := make([]bool, len(fill))
	for i := range fill {
		far[i] = d[i] > r*r
	}
	de := edt(far, N)
	m := append([]bool(nil), fill...)
	for i := range m {
		if where[i] && de[i] > r*r {
			m[i] = true
		}
	}
	return m
}

// edt is the squared distance from each sample of an N×N grid to the
// nearest one set (Felzenszwalb and Huttenlocher's, a row then a column at
// a time).
func edt(set []bool, N int) []float64 {
	const inf = 1e20
	f := make([]float64, N*N)
	for i, s := range set {
		if !s {
			f[i] = inf
		}
	}
	d := make([]float64, N)
	v := make([]int, N)
	z := make([]float64, N+1)
	g := make([]float64, N)
	pass := func(get func(i int) float64, put func(i int, x float64)) {
		for i := range N {
			g[i] = get(i)
		}
		k := 0
		v[0], z[0], z[1] = 0, -inf, inf
		for q := 1; q < N; q++ {
			s := ((g[q] + float64(q*q)) - (g[v[k]] + float64(v[k]*v[k]))) / float64(2*q-2*v[k])
			for s <= z[k] {
				k--
				s = ((g[q] + float64(q*q)) - (g[v[k]] + float64(v[k]*v[k]))) / float64(2*q-2*v[k])
			}
			k++
			v[k], z[k], z[k+1] = q, s, inf
		}
		k = 0
		for q := range N {
			for z[k+1] < float64(q) {
				k++
			}
			dq := float64(q - v[k])
			d[q] = dq*dq + g[v[k]]
		}
		for i := range N {
			put(i, d[i])
		}
	}
	for x := range N {
		pass(func(i int) float64 { return f[i*N+x] }, func(i int, v float64) { f[i*N+x] = v })
	}
	for y := range N {
		pass(func(i int) float64 { return f[y*N+i] }, func(i int, v float64) { f[y*N+i] = v })
	}
	return f
}

// The tray bird's flap is the header logo's (internal/gui/assets/app.css,
// .logo.wag): the drawing cut into body, tail and wing by the same clip
// paths, each piece turned about the same point through the same keyframes
// over the same .9s, cubic-bezier(.3, 0, .3, 1) between each two of them,
// and the whole bird bobbing about its feet. Keep the two alike.
const (
	flapSecs  = 0.9
	flapEvery = 0.03 // a frame every 30ms: internal/gui's flap plays them so
	// the clip paths of index.html's #bird-body (even-odd: the wings are cut
	// out of it), #bird-tail and #bird-wing, their H and V written as L for
	// parse
	clipBody = "M0 0L44 0L44 44L0 44Z M0 18L10.5 18L10.5 35.6L0 35.6Z M33.5 18L44 18L44 35.6L33.5 35.6Z"
	clipTail = "M0 18L10.5 18L10.5 35.6L0 35.6Z"
	clipWing = "M33.5 18L44 18L44 35.6L33.5 35.6Z"
)

// A keyframe: at is the fraction of the animation, deg the rotation.
type key struct{ at, deg float64 }

var (
	wingKeys = []key{{0, 0}, {.12, -10}, {.26, 3}, {.40, -8}, {.56, 2}, {.72, -3}, {1, 0}}
	tailKeys = []key{{0, 0}, {.18, 16}, {.36, -7}, {.54, 9}, {.72, -3}, {.86, 2}, {1, 0}}
	bobKeys  = []key{{0, 0}, {.18, -4}, {.40, 2}, {.62, -1}, {1, 0}}
	// transform-origin, in the viewBox (the penguin's wings and feet)
	wingAt, tailAt, bobAt = [2]float64{35.4, 19.25}, [2]float64{8.6, 19.25}, [2]float64{22, 41.3}
)

// trayFlap writes the frames the tray icon plays when it is clicked,
// flap-01.png on, one every flapEvery of the animation, the still bird at
// both ends left out. Each is hinted as tray() is: moved as far onto the
// grid, and each piece's rim as wide, so the ring doesn't thin as it flaps.
func trayFlap(dir string, S int) error {
	bird := parse(silhouetteSVG)
	body, tail, wing := parse(`d="`+clipBody+`"`), parse(`d="`+clipTail+`"`), parse(`d="`+clipWing+`"`)
	n := int(math.Round(flapSecs / flapEvery))
	const ss = 8
	k := float64(S) / 44
	off := float64(S) / 2 * (1 - trayK)
	h := macHint(S)
	sx, sy := snapped(bird, k*trayK, off, off)
	if h.upright {
		sx = off
	}
	sx, sy = (sx-off)/k, (sy-off)/k // in the drawing's units
	rim := h.rim * ss
	for f := 1; f < n; f++ {
		t := float64(f) / float64(n)
		bob, tl, wg := keyed(bobKeys, t), keyed(tailKeys, t), keyed(wingKeys, t)
		// each piece is the bird and its clip path both turned as CSS turns
		// the piece's group: the bob outside, the piece's own turn inside
		m := func(rings [][][2]float64, at [2]float64, deg float64) []bool {
			moved := make([][][2]float64, len(rings))
			for i, r := range rings {
				moved[i] = make([][2]float64, len(r))
				for j, p := range r {
					q := turn(turn(p, at, deg), bobAt, bob)
					// shrunk about the middle, as tray() draws the still bird
					moved[i][j] = [2]float64{22 + (q[0]-22)*trayK + sx, 22 + (q[1]-22)*trayK + sy}
				}
			}
			return mask(moved, S*ss, k*ss)
		}
		N := S * ss
		// the bird turned as a piece is, its holes' rims widened
		b := func(at [2]float64, deg float64) []bool {
			return rimmed(m(bird, at, deg), m(bird[:1], at, deg), N, rim)
		}
		pieces := [][2][]bool{
			{b(tailAt, 0), m(body, tailAt, 0)},
			{b(tailAt, tl), m(tail, tailAt, tl)},
			{b(wingAt, wg), m(wing, wingAt, wg)},
		}
		img := image.NewNRGBA(image.Rect(0, 0, S, S))
		for py := 0; py < S; py++ {
			for px := 0; px < S; px++ {
				hit := 0
				for sy := 0; sy < ss; sy++ {
					for sx := 0; sx < ss; sx++ {
						i := (py*ss+sy)*N + px*ss + sx
						for _, pc := range pieces {
							if pc[0][i] && pc[1][i] {
								hit++
								break
							}
						}
					}
				}
				img.SetNRGBA(px, py, color.NRGBA{0, 0, 0, uint8(float64(hit)/(ss*ss)*255 + 0.5)})
			}
		}
		out, err := os.Create(fmt.Sprintf("%s/flap-%02d.png", dir, f))
		if err != nil {
			return err
		}
		err = png.Encode(out, img)
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// keyed is the rotation at t of keyframes played as CSS plays them, each
// step eased by cubic-bezier(.3, 0, .3, 1).
func keyed(ks []key, t float64) float64 {
	for i := 1; i < len(ks); i++ {
		if t <= ks[i].at {
			a, b := ks[i-1], ks[i]
			return a.deg + (b.deg-a.deg)*ease((t-a.at)/(b.at-a.at))
		}
	}
	return ks[len(ks)-1].deg
}

// ease is cubic-bezier(.3, 0, .3, 1): x found for the curve's parameter by
// bisection, and its y.
func ease(x float64) float64 {
	bez := func(u, p1, p2 float64) float64 { return 3*u*(1-u)*(1-u)*p1 + 3*u*u*(1-u)*p2 + u*u*u }
	lo, hi := 0.0, 1.0
	for range 40 {
		m := (lo + hi) / 2
		if bez(m, .3, .3) < x {
			lo = m
		} else {
			hi = m
		}
	}
	return bez((lo+hi)/2, 0, 1)
}

// turn rotates p about o by deg degrees, clockwise on screen as CSS's
// rotate() is.
func turn(p, o [2]float64, deg float64) [2]float64 {
	a := deg * math.Pi / 180
	s, c := math.Sin(a), math.Cos(a)
	dx, dy := p[0]-o[0], p[1]-o[1]
	return [2]float64{o[0] + dx*c - dy*s, o[1] + dx*s + dy*c}
}

// mask is which of an n×n grid of samples, k to a unit, fall in the
// rings, even-odd.
func mask(rings [][][2]float64, n int, k float64) []bool {
	out := make([]bool, n*n)
	var xs []float64
	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) / k
		xs = xs[:0]
		for _, r := range rings {
			for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
				a, b := r[j], r[i]
				if (a[1] > v) != (b[1] > v) {
					xs = append(xs, (a[0]+(v-a[1])*(b[0]-a[0])/(b[1]-a[1]))*k)
				}
			}
		}
		sort.Float64s(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			lo := int(math.Max(0, math.Ceil(xs[i]-0.5)))
			hi := int(math.Min(float64(n), math.Ceil(xs[i+1]-0.5)))
			for x := lo; x < hi; x++ {
				out[y*n+x] = true
			}
		}
	}
	return out
}

// glyph is the bird alone, black on clear, as big on an n-pixel canvas as
// app draws it on its tile: the layer of build/darwin/AppIcon.icon, which
// macOS 26 lays on a tile of its own, light or dark (#117).
func glyph(n int) image.Image {
	S := float64(n)
	k := S * 0.8 / 44
	o := S/2 - 22*k
	cov := coverage(parse(silhouetteSVG), n, 4, k, o, o)
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, a := range cov {
		img.SetNRGBA(i%n, i/n, color.NRGBA{0, 0, 0, uint8(a*255 + 0.5)})
	}
	return img
}

// app draws a rounded square, white shading to the palest grey, with the
// bird on it in ink, on macOS's icon grid: the tile is ~80% of the
// canvas, the rest left clear as the Dock and Finder expect.
func app(n int, dark bool) image.Image {
	S := float64(n)
	inset := S * 0.1
	return tile(n, inset, (S-2*inset)*0.225, dark)
}

// win is the same tile as Windows draws an app's icon: filling its square,
// as the icons beside it in the taskbar, the tray and Start do. On macOS's
// grid it was a fifth smaller than its neighbours there (dzxx0496). A
// pixel is left round it from 32px up, a 32nd of the side, so the rounded
// corners' soft edge stays inside the square; under 32px that pixel would
// be most of the margin and only blur the edge, so the tile meets it.
func win(n int) image.Image {
	inset := float64(n / 32)
	return tile(n, inset, (float64(n)-2*inset)*0.2, false)
}

// tile draws the rounded square inset from each edge of an n-pixel canvas,
// its corners of the given radius, and the penguin on it at .8 of its side.
// The colour drawing is used on the light tile; a dark tile (macOS 26's
// dark appearance) keeps the silhouette in white, so the ink reads.
func tile(n int, inset, radius float64, dark bool) image.Image {
	S := float64(n)
	side := S - 2*inset
	k := side * 0.8 / 44
	o := inset + side/2 - 22*k
	ss := 4
	if n <= 64 {
		ss = 8
	} else if n >= 1024 {
		ss = 2
	}
	if dark {
		bird := coverage(parse(silhouetteSVG), n, ss, k, o, o)
		if n < 64 {
			bird = hinted(n, k, o, o, trayHint(n))
		}
		bg1, bg2, ink := 0x3a, 0x22, 0xf4
		img := image.NewNRGBA(image.Rect(0, 0, n, n))
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				cov, _ := tileSamples(x, y, ss, inset, side, radius)
				if cov == 0 {
					continue
				}
				t := float64(y) / S
				bg := float64(bg1)*(1-t) + float64(bg2)*t
				a := bird[y*n+x]
				g := uint8(bg*(1-a) + float64(ink)*a + 0.5)
				img.SetNRGBA(x, y, color.NRGBA{g, g, g, uint8(float64(cov)/float64(ss*ss)*255 + 0.5)})
			}
		}
		return img
	}
	N := n * ss
	buf := make([]color.NRGBA, N*N)
	shape := fullSVG
	if n < 64 {
		shape = smallSVG
	}
	fillShapes(buf, parseArt(shape), N, ss, k, o, o)
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var sumR, sumG, sumB, cov float64
			t := float64(y) / S
			bg := math.Round(0xff*(1-t) + 0xec*t)
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := float64(x) + (float64(sx)+0.5)/float64(ss)
					fy := float64(y) + (float64(sy)+0.5)/float64(ss)
					if !roundRect(fx, fy, inset, inset, side, side, radius) {
						continue
					}
					cov++
					c := buf[(y*ss+sy)*N+x*ss+sx]
					if c.A != 0 {
						sumR += float64(c.R)
						sumG += float64(c.G)
						sumB += float64(c.B)
					} else {
						sumR += bg
						sumG += bg
						sumB += bg
					}
				}
			}
			if cov == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(sumR/cov + 0.5), G: uint8(sumG/cov + 0.5), B: uint8(sumB/cov + 0.5),
				A: uint8(cov/float64(ss*ss)*255 + 0.5),
			})
		}
	}
	return img
}

// tileSamples is how many of an output pixel's ss×ss samples lie in the
// rounded tile, and the ss×ss fraction as the old alpha.
func tileSamples(x, y, ss int, inset, side, radius float64) (int, float64) {
	n := 0
	for sy := 0; sy < ss; sy++ {
		for sx := 0; sx < ss; sx++ {
			fx := float64(x) + (float64(sx)+0.5)/float64(ss)
			fy := float64(y) + (float64(sy)+0.5)/float64(ss)
			if roundRect(fx, fy, inset, inset, side, side, radius) {
				n++
			}
		}
	}
	return n, float64(n) / float64(ss*ss)
}

// artShape is one shape of the colour drawing: an ellipse, circle or path
// flattened to closed rings in the 44-unit viewBox, and its fill.
type artShape struct {
	id    string
	fill  color.NRGBA
	rings [][][2]float64
}

// parseArt reads the ellipses, circles and paths of a colour SVG in
// document order, each with its fill.
func parseArt(svg string) []artShape {
	dec := xml.NewDecoder(strings.NewReader(svg))
	var out []artShape
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		st, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attr := map[string]string{}
		for _, a := range st.Attr {
			attr[a.Name.Local] = a.Value
		}
		num := func(k string) float64 { v, _ := strconv.ParseFloat(attr[k], 64); return v }
		fill, ok := hexColor(attr["fill"])
		if !ok {
			continue
		}
		sh := artShape{id: attr["id"], fill: fill}
		switch st.Name.Local {
		case "ellipse", "circle":
			cx, cy := num("cx"), num("cy")
			rx, ry := num("rx"), num("ry")
			if st.Name.Local == "circle" {
				rx, ry = num("r"), num("r")
			}
			var ring [][2]float64
			for i := 0; i < 64; i++ {
				a := float64(i) / 64 * 2 * math.Pi
				ring = append(ring, [2]float64{cx + rx*math.Cos(a), cy + ry*math.Sin(a)})
			}
			sh.rings = [][][2]float64{ring}
		case "path":
			sh.rings = parseD(attr["d"])
		default:
			continue
		}
		if len(sh.rings) > 0 {
			out = append(out, sh)
		}
	}
	return out
}

// hexColor reads #RRGGBB.
func hexColor(s string) (color.NRGBA, bool) {
	if len(s) != 7 || s[0] != '#' {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, true
}

// parseD flattens absolute M, L, C, Q and Z paths to closed rings.
func parseD(d string) [][][2]float64 {
	f := strings.Fields(strings.NewReplacer("M", " M ", "L", " L ", "C", " C ", "Q", " Q ", "Z", " Z ", ",", " ").Replace(d))
	num := func(i int) float64 { x, _ := strconv.ParseFloat(f[i], 64); return x }
	var rings [][][2]float64
	var pts [][2]float64
	cmd := ""
	for i := 0; i < len(f); {
		if c := f[i]; c == "M" || c == "L" || c == "C" || c == "Q" || c == "Z" {
			cmd = c
			i++
		}
		switch cmd {
		case "M", "L":
			if cmd == "M" && len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
			pts = append(pts, [2]float64{num(i), num(i + 1)})
			i += 2
			cmd = "L"
		case "C":
			p := pts[len(pts)-1]
			c := [8]float64{p[0], p[1], num(i), num(i + 1), num(i + 2), num(i + 3), num(i + 4), num(i + 5)}
			for s := 1; s <= 12; s++ {
				t := float64(s) / 12
				m := 1 - t
				pts = append(pts, [2]float64{
					m*m*m*c[0] + 3*m*m*t*c[2] + 3*m*t*t*c[4] + t*t*t*c[6],
					m*m*m*c[1] + 3*m*m*t*c[3] + 3*m*t*t*c[5] + t*t*t*c[7],
				})
			}
			i += 6
		case "Q":
			p := pts[len(pts)-1]
			c := [6]float64{p[0], p[1], num(i), num(i + 1), num(i + 2), num(i + 3)}
			for s := 1; s <= 10; s++ {
				t := float64(s) / 10
				m := 1 - t
				pts = append(pts, [2]float64{
					m*m*c[0] + 2*m*t*c[2] + t*t*c[4],
					m*m*c[1] + 2*m*t*c[3] + t*t*c[5],
				})
			}
			i += 4
		case "Z":
			if len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
		default:
			i++
		}
	}
	if len(pts) > 0 {
		rings = append(rings, pts)
	}
	return rings
}

// fillShapes paints shapes onto an N×N grid of samples (ss to a pixel, k to a
// unit, the drawing at ox, oy), later shapes over earlier ones; empty samples
// keep alpha 0, painted ones get the shape's colour, alpha 255. Even-odd.
func fillShapes(buf []color.NRGBA, shapes []artShape, N, ss int, k, ox, oy float64) {
	var xs []float64
	for _, sh := range shapes {
		for sy := 0; sy < N; sy++ {
			v := ((float64(sy)+0.5)/float64(ss) - oy) / k
			xs = xs[:0]
			for _, r := range sh.rings {
				for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
					a, b := r[j], r[i]
					if (a[1] > v) != (b[1] > v) {
						xs = append(xs, (a[0]+(v-a[1])*(b[0]-a[0])/(b[1]-a[1]))*k*float64(ss)+ox*float64(ss))
					}
				}
			}
			sort.Float64s(xs)
			for i := 0; i+1 < len(xs); i += 2 {
				lo := int(math.Max(0, math.Ceil(xs[i]-0.5)))
				hi := int(math.Min(float64(N), math.Ceil(xs[i+1]-0.5)))
				for x := lo; x < hi; x++ {
					buf[sy*N+x] = sh.fill
				}
			}
		}
	}
}

// web draws the logo for novadesk web's accent tint: the black silhouette
// with its white belly on the palest grey ground, full-bleed and opaque, so
// markPNG can mix every grey pixel toward the chosen accent.
func web(n int) image.Image {
	ss := 4
	if n >= 512 {
		ss = 2
	}
	N := n * ss
	S := float64(n)
	k := S * 0.8 / 44
	o := S/2 - 22*k
	buf := make([]color.NRGBA, N*N)
	for sy := 0; sy < N; sy++ {
		t := (float64(sy) + 0.5) / float64(N)
		v := uint8(math.Round(253 + (238-253)*t))
		row := buf[sy*N : (sy+1)*N]
		for i := range row {
			row[i] = color.NRGBA{v, v, v, 255}
		}
	}
	for _, sh := range parseArt(smallSVG) {
		if sh.id == "belly" {
			sh.fill = color.NRGBA{255, 255, 255, 255}
			fillShapes(buf, []artShape{sh}, N, ss, k, o, o)
		}
	}
	fillShapes(buf, []artShape{{fill: color.NRGBA{0, 0, 0, 255}, rings: parse(silhouetteSVG)}}, N, ss, k, o, o)
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := buf[(y*ss+sy)*N+x*ss+sx]
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
				}
			}
			div := float64(ss * ss)
			img.SetNRGBA(x, y, color.NRGBA{uint8(r/div + 0.5), uint8(g/div + 0.5), uint8(b/div + 0.5), 255})
		}
	}
	return img
}

// trayICOSizes are the sizes Windows asks a tray icon for (SM_CXSMICON):
// 16px at 100% scaling, 20, 24, 32 and 40 at 125% to 250%, and 48 and 64
// beyond. Wails picks the one it needs from the .ico, where a single PNG
// was scaled down by the system and blurred.
var trayICOSizes = []int{16, 20, 24, 32, 40, 48, 64}

// winICO writes win's tile at each size into one .ico, each image a PNG
// (Windows Vista on reads them).
func winICO(out string, sizes []int) error {
	var pngs [][]byte
	for _, n := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, win(n)); err != nil {
			return err
		}
		pngs = append(pngs, b.Bytes())
	}
	var ico bytes.Buffer
	le := binary.LittleEndian
	ico.Write(le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 1), uint16(len(sizes))))
	at := 6 + 16*len(sizes)
	for i, n := range sizes {
		d := byte(n)
		if n >= 256 {
			d = 0
		}
		e := []byte{d, d, 0, 0}
		e = le.AppendUint16(e, 1)  // planes
		e = le.AppendUint16(e, 32) // bits per pixel
		e = le.AppendUint32(e, uint32(len(pngs[i])))
		e = le.AppendUint32(e, uint32(at))
		ico.Write(e)
		at += len(pngs[i])
	}
	for _, p := range pngs {
		ico.Write(p)
	}
	return os.WriteFile(out, ico.Bytes(), 0o644)
}

// coverage rasterises a shape, scaled by k and moved to (ox, oy), onto an n×n
// grid of pixels with ss×ss samples each, and gives each pixel's coverage in
// 0..1. It fills even-odd, a scanline at a time.
func coverage(rings [][][2]float64, n, ss int, k, ox, oy float64) []float64 {
	cov := make([]float64, n*n)
	per := 1 / float64(ss*ss)
	var xs []float64
	for y := 0; y < n*ss; y++ {
		v := ((float64(y)+0.5)/float64(ss) - oy) / k
		xs = xs[:0]
		for _, r := range rings {
			for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
				a, b := r[j], r[i]
				if (a[1] > v) != (b[1] > v) {
					u := a[0] + (v-a[1])*(b[0]-a[0])/(b[1]-a[1])
					xs = append(xs, (u*k+ox)*float64(ss))
				}
			}
		}
		sort.Float64s(xs)
		row := cov[(y/ss)*n:][:n]
		for i := 0; i+1 < len(xs); i += 2 {
			// sample centres x+0.5 that fall between the two crossings
			lo := int(math.Max(0, math.Ceil(xs[i]-0.5)))
			hi := int(math.Min(float64(n*ss), math.Ceil(xs[i+1]-0.5)))
			for x := lo; x < hi; x++ {
				row[x/ss] += per
			}
		}
	}
	return cov
}

// parse reads the path out of one of the SVGs: absolute M, L, C and Z
// commands, each curve cut into short segments, one polygon per subpath.
func parse(svg string) [][][2]float64 {
	d := svg[strings.Index(svg, ` d="`)+4:]
	d = d[:strings.IndexByte(d, '"')]
	f := strings.Fields(strings.NewReplacer("M", " M ", "L", " L ", "C", " C ", "Z", " Z ").Replace(d))
	num := func(i int) float64 { x, _ := strconv.ParseFloat(f[i], 64); return x }
	var rings [][][2]float64
	var pts [][2]float64
	cmd := ""
	for i := 0; i < len(f); {
		if c := f[i]; c == "M" || c == "L" || c == "C" || c == "Z" {
			cmd = c
			i++
		}
		switch cmd {
		case "M", "L":
			if cmd == "M" && len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
			pts = append(pts, [2]float64{num(i), num(i + 1)})
			i += 2
			cmd = "L" // further pairs after M are lines
		case "C":
			p := pts[len(pts)-1]
			c := [8]float64{p[0], p[1], num(i), num(i + 1), num(i + 2), num(i + 3), num(i + 4), num(i + 5)}
			for s := 1; s <= 8; s++ {
				t := float64(s) / 8
				m := 1 - t
				pts = append(pts, [2]float64{
					m*m*m*c[0] + 3*m*m*t*c[2] + 3*m*t*t*c[4] + t*t*t*c[6],
					m*m*m*c[1] + 3*m*m*t*c[3] + 3*m*t*t*c[5] + t*t*t*c[7],
				})
			}
			i += 6
		case "Z":
			if len(pts) > 0 {
				rings, pts = append(rings, pts), nil
			}
		}
	}
	if len(pts) > 0 {
		rings = append(rings, pts)
	}
	return rings
}

// roundRect is a rounded square: true inside it.
func roundRect(px, py, x, y, w, h, r float64) bool {
	if px < x || py < y || px > x+w || py > y+h {
		return false
	}
	cx := math.Max(x+r, math.Min(px, x+w-r))
	cy := math.Max(y+r, math.Min(py, y+h-r))
	return math.Hypot(px-cx, py-cy) <= r
}
