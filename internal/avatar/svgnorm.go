package avatar

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var pathAttrRe = regexp.MustCompile(`\bd="([^"]*)"`)

// normalizeSVGArcs rewrites SVG elliptical arc commands (a/A) in every path's
// d attribute into equivalent cubic Bézier commands (C). srwiley/oksvg has
// known bugs with elliptical arcs (wrong sweep/multi-arc indexing), which
// causes bulging artifacts when rasterizing Notionists SVGs to PNG.
func normalizeSVGArcs(svg []byte) []byte {
	return pathAttrRe.ReplaceAllFunc(svg, func(match []byte) []byte {
		sub := pathAttrRe.FindSubmatch(match)
		if len(sub) != 2 {
			return match
		}
		d := string(sub[1])
		if !strings.ContainsAny(d, "aA") {
			return match
		}
		return []byte(`d="` + rewriteArcs(d) + `"`)
	})
}

func rewriteArcs(d string) string {
	var out strings.Builder
	out.Grow(len(d) + 64)

	i := 0
	n := len(d)
	var cmd byte
	var curX, curY, startX, startY float64

	skipSep := func() {
		for i < n && (d[i] == ' ' || d[i] == '\t' || d[i] == '\r' || d[i] == '\n' || d[i] == ',') {
			i++
		}
	}
	readNum := func() (float64, bool) {
		skipSep()
		if i >= n {
			return 0, false
		}
		start := i
		if d[i] == '+' || d[i] == '-' {
			i++
		}
		hasDot := false
		hasDigit := false
		for i < n {
			c := d[i]
			if c >= '0' && c <= '9' {
				hasDigit = true
				i++
			} else if c == '.' && !hasDot {
				hasDot = true
				i++
			} else {
				break
			}
		}
		if !hasDigit {
			i = start
			return 0, false
		}
		if i < n && (d[i] == 'e' || d[i] == 'E') {
			j := i + 1
			if j < n && (d[j] == '+' || d[j] == '-') {
				j++
			}
			expStart := j
			for j < n && d[j] >= '0' && d[j] <= '9' {
				j++
			}
			if j > expStart {
				i = j
			}
		}
		v, err := strconv.ParseFloat(d[start:i], 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	readFlag := func() (float64, bool) {
		skipSep()
		if i >= n {
			return 0, false
		}
		if d[i] == '0' {
			i++
			return 0, true
		}
		if d[i] == '1' {
			i++
			return 1, true
		}
		return 0, false
	}

	writeNum := func(v float64) {
		out.WriteString(strconv.FormatFloat(v, 'f', 2, 64))
	}

	for {
		skipSep()
		if i >= n {
			break
		}
		c := d[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			cmd = c
			i++
		} else if cmd == 0 {
			break
		}

		switch cmd {
		case 'M', 'm':
			x, ok1 := readNum()
			y, ok2 := readNum()
			if !ok1 || !ok2 {
				return d
			}
			if cmd == 'm' {
				x += curX
				y += curY
			}
			curX, curY, startX, startY = x, y, x, y
			out.WriteByte('M')
			writeNum(x)
			out.WriteByte(' ')
			writeNum(y)
			out.WriteByte(' ')
			// Subsequent pairs are implicit lineto.
			if cmd == 'm' {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L', 'l':
			x, ok1 := readNum()
			y, ok2 := readNum()
			if !ok1 || !ok2 {
				return d
			}
			if cmd == 'l' {
				x += curX
				y += curY
			}
			curX, curY = x, y
			out.WriteByte('L')
			writeNum(x)
			out.WriteByte(' ')
			writeNum(y)
			out.WriteByte(' ')
		case 'H', 'h':
			x, ok := readNum()
			if !ok {
				return d
			}
			if cmd == 'h' {
				x += curX
			}
			curX = x
			out.WriteByte('H')
			writeNum(x)
			out.WriteByte(' ')
		case 'V', 'v':
			y, ok := readNum()
			if !ok {
				return d
			}
			if cmd == 'v' {
				y += curY
			}
			curY = y
			out.WriteByte('V')
			writeNum(y)
			out.WriteByte(' ')
		case 'C', 'c':
			var p [6]float64
			for k := 0; k < 6; k++ {
				v, ok := readNum()
				if !ok {
					return d
				}
				p[k] = v
			}
			if cmd == 'c' {
				for k := 0; k < 6; k += 2 {
					p[k] += curX
					p[k+1] += curY
				}
			}
			curX, curY = p[4], p[5]
			out.WriteByte('C')
			for k := 0; k < 6; k++ {
				writeNum(p[k])
				out.WriteByte(' ')
			}
		case 'S', 's', 'Q', 'q':
			var p [4]float64
			for k := 0; k < 4; k++ {
				v, ok := readNum()
				if !ok {
					return d
				}
				p[k] = v
			}
			if cmd == 's' || cmd == 'q' {
				for k := 0; k < 4; k += 2 {
					p[k] += curX
					p[k+1] += curY
				}
			}
			curX, curY = p[2], p[3]
			if cmd == 's' {
				out.WriteByte('S')
			} else if cmd == 'q' {
				out.WriteByte('Q')
			} else {
				out.WriteByte(cmd)
			}
			for k := 0; k < 4; k++ {
				writeNum(p[k])
				out.WriteByte(' ')
			}
		case 'T', 't':
			x, ok1 := readNum()
			y, ok2 := readNum()
			if !ok1 || !ok2 {
				return d
			}
			if cmd == 't' {
				x += curX
				y += curY
			}
			curX, curY = x, y
			out.WriteByte('T')
			writeNum(x)
			out.WriteByte(' ')
			writeNum(y)
			out.WriteByte(' ')
		case 'A', 'a':
			rx, ok1 := readNum()
			ry, ok2 := readNum()
			xRot, ok3 := readNum()
			largeArc, ok4 := readFlag()
			sweep, ok5 := readFlag()
			x, ok6 := readNum()
			y, ok7 := readNum()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
				return d
			}
			if cmd == 'a' {
				x += curX
				y += curY
			}
			cubics := arcToCubics(curX, curY, rx, ry, xRot, largeArc != 0, sweep != 0, x, y)
			for _, seg := range cubics {
				fmt.Fprintf(&out, "C%.2f %.2f %.2f %.2f %.2f %.2f ", seg[0], seg[1], seg[2], seg[3], seg[4], seg[5])
			}
			curX, curY = x, y
		case 'Z', 'z':
			curX, curY = startX, startY
			out.WriteByte('Z')
		default:
			return d
		}
	}
	return out.String()
}

// arcToCubics implements W3C SVG 1.1 Appendix F.6.5/F.6.6 conversion from
// endpoint parameterization to cubic Bézier segments.
func arcToCubics(x1, y1, rx, ry, phiDeg float64, largeArc, sweep bool, x2, y2 float64) [][6]float64 {
	if x1 == x2 && y1 == y2 {
		return nil
	}
	rx = math.Abs(rx)
	ry = math.Abs(ry)
	if rx == 0 || ry == 0 {
		return [][6]float64{{x1, y1, x2, y2, x2, y2}}
	}

	phi := phiDeg * math.Pi / 180
	cosPhi := math.Cos(phi)
	sinPhi := math.Sin(phi)

	dx2 := (x1 - x2) / 2
	dy2 := (y1 - y2) / 2
	x1p := cosPhi*dx2 + sinPhi*dy2
	y1p := -sinPhi*dx2 + cosPhi*dy2

	rxSq := rx * rx
	rySq := ry * ry
	x1pSq := x1p * x1p
	y1pSq := y1p * y1p

	lambda := x1pSq/rxSq + y1pSq/rySq
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx *= s
		ry *= s
		rxSq = rx * rx
		rySq = ry * ry
	}

	num := math.Max(0, rxSq*rySq-rxSq*y1pSq-rySq*x1pSq)
	den := rxSq*y1pSq + rySq*x1pSq
	coef := 0.0
	if den > 0 {
		coef = math.Sqrt(num / den)
	}
	if largeArc == sweep {
		coef = -coef
	}

	cxp := coef * (rx * y1p / ry)
	cyp := coef * (-ry * x1p / rx)

	cx := cosPhi*cxp - sinPhi*cyp + (x1+x2)/2
	cy := sinPhi*cxp + cosPhi*cyp + (y1+y2)/2

	vecAngle := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		lenProd := math.Hypot(ux, uy) * math.Hypot(vx, vy)
		if lenProd == 0 {
			return 0
		}
		cosVal := math.Max(-1, math.Min(1, dot/lenProd))
		ang := math.Acos(cosVal)
		if ux*vy-uy*vx < 0 {
			ang = -ang
		}
		return ang
	}

	theta1 := vecAngle(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dTheta := vecAngle((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dTheta > 0 {
		dTheta -= 2 * math.Pi
	} else if sweep && dTheta < 0 {
		dTheta += 2 * math.Pi
	}

	segs := int(math.Ceil(math.Abs(dTheta) / (math.Pi / 2)))
	if segs < 1 {
		segs = 1
	}
	step := dTheta / float64(segs)

	mapPt := func(ux, uy float64) (float64, float64) {
		ex := rx * ux
		ey := ry * uy
		return cosPhi*ex - sinPhi*ey + cx, sinPhi*ex + cosPhi*ey + cy
	}

	out := make([][6]float64, 0, segs)
	alpha := (4.0 / 3.0) * math.Tan(step/4.0)
	t1 := theta1
	for i := 0; i < segs; i++ {
		t2 := t1 + step
		c1, s1 := math.Cos(t1), math.Sin(t1)
		c2, s2 := math.Cos(t2), math.Sin(t2)

		p1x, p1y := mapPt(c1-alpha*s1, s1+alpha*c1)
		p2x, p2y := mapPt(c2+alpha*s2, s2-alpha*c2)
		ex, ey := mapPt(c2, s2)
		if i == segs-1 {
			ex, ey = x2, y2
		}
		out = append(out, [6]float64{p1x, p1y, p2x, p2y, ex, ey})
		t1 = t2
	}
	return out
}
