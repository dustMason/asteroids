package world

import (
	"github.com/JamesLMilner/pip-go"
	vv "golang.org/x/image/vector"
	"image"
	"image/draw"
	"math"
)

type body struct {
	form    []vector // a list of points around a closed shape
	pos     *vector
	heading *vector
	vec     *vector
	char    rune
}

func (b *body) Draw(r *vv.Rasterizer, transform rasterTransform) {
	if len(b.form) == 0 {
		return
	}

	r.DrawOp = draw.Src
	first := b.form[0]
	r.MoveTo(transform.X(first.x+b.pos.x), transform.Y(first.y+b.pos.y))
	for _, v := range b.form[1:] {
		r.LineTo(transform.X(v.x+b.pos.x), transform.Y(v.y+b.pos.y))
	}
	r.ClosePath()
}

func (b *body) Char() rune {
	return b.char
}

func (b *body) rotate(degrees float64) {
	origin := b.form[0]
	radians := degrees * math.Pi / 180
	cos := math.Cos(radians)
	sin := math.Sin(radians)
	newForm := make([]vector, len(b.form))
	newForm[0] = origin
	for i, fp := range b.form[1:] {
		x2 := fp.x - origin.x
		y2 := fp.y - origin.y
		newForm[i+1] = vector{
			x: x2*cos - y2*sin + origin.x,
			y: x2*sin + y2*cos + origin.y,
		}
	}
	b.form = newForm
	b.heading.rotate(degrees)
}

func (b *body) tick() {
	newPos := b.pos.add(*b.vec)
	b.pos = &newPos
}

func (b *body) collidesWith(ob *body) bool {
	bps := make([]pip.Point, 0, len(b.form))
	for _, bp := range b.form {
		bps = append(bps, pip.Point{X: bp.x + b.pos.x, Y: bp.y + b.pos.y})
	}
	polygon := pip.Polygon{Points: bps}
	for _, obp := range ob.form {
		point := pip.Point{X: obp.x + ob.pos.x, Y: obp.y + ob.pos.y}
		if pip.PointInPolygon(point, polygon) {
			return true
		}
	}
	return false
}

func (b *body) overlaps(ob *body) bool {
	return b.collidesWith(ob) || ob.collidesWith(b)
}

func (b *body) containsPoint(p vector) bool {
	points := make([]pip.Point, 0, len(b.form))
	for _, bp := range b.form {
		points = append(points, pip.Point{X: bp.x + b.pos.x, Y: bp.y + b.pos.y})
	}
	return pip.PointInPolygon(pip.Point{X: p.x, Y: p.y}, pip.Polygon{Points: points})
}

func pointsToVectors(points []image.Point) []vector {
	vecs := make([]vector, len(points))
	for i, p := range points {
		vecs[i] = vector{x: float64(p.X), y: float64(p.Y)}
	}
	return vecs
}
