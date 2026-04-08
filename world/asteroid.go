package world

import (
	"math"
	"math/rand"
)

type asteroid struct {
	body
	size asteroidSize
}

type asteroidSize int

const (
	asteroidSizeSmall asteroidSize = iota + 1
	asteroidSizeMedium
	asteroidSizeLarge
)

func newAsteroid(pos vector, vec vector) *asteroid {
	return newAsteroidWithSize(pos, vec, asteroidSizeLarge)
}

func newAsteroidWithSize(pos vector, vec vector, size asteroidSize) *asteroid {
	return &asteroid{
		size: size,
		body: body{
			form:    organicAsteroidForm(size.radius(), size.vertexCount(), rand.Float64),
			pos:     &pos,
			char:    '%',
			heading: &vector{0, 1},
			vec:     &vec,
		},
	}
}

func (a *asteroid) split() []*asteroid {
	childSize, ok := a.size.childSize()
	if !ok {
		return nil
	}

	children := make([]*asteroid, 0, 2)
	for i := 0; i < 2; i++ {
		separation := randomVector(childSize.radius() * 0.7)
		pos := a.pos.add(separation)
		vec := a.vec.add(randomVector(a.splitImpulse()))
		children = append(children, newAsteroidWithSize(pos, vec, childSize))
	}
	return children
}

func (a *asteroid) splitImpulse() float64 {
	return 0.15 + a.vec.length()*0.5
}

func (s asteroidSize) childSize() (asteroidSize, bool) {
	switch s {
	case asteroidSizeLarge:
		return asteroidSizeMedium, true
	case asteroidSizeMedium:
		return asteroidSizeSmall, true
	}
	return asteroidSizeSmall, false
}

func (s asteroidSize) radius() float64 {
	switch s {
	case asteroidSizeSmall:
		return 2.0
	case asteroidSizeMedium:
		return 3.8
	case asteroidSizeLarge:
		return 6.5
	}
	return 3.8
}

func (s asteroidSize) vertexCount() int {
	switch s {
	case asteroidSizeSmall:
		return 7
	case asteroidSizeMedium:
		return 10
	case asteroidSizeLarge:
		return 13
	}
	return 10
}

func organicAsteroidForm(radius float64, vertices int, jitter func() float64) []vector {
	points := make([]vector, vertices)
	for i := range points {
		theta := float64(i) / float64(vertices) * math.Pi * 2
		r := radius * (0.75 + jitter()*0.35)
		points[i] = vector{
			x: math.Cos(theta) * r,
			y: math.Sin(theta) * r,
		}
	}
	return points
}
