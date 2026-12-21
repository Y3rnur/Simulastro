package presets

import (
	"math"
)

const G = 6.67430e-11

type Body struct {
	ID     int     `json:"id"`
	Mass   float64 `json:"mass"`
	Radius float64 `json:"radius"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Vx     float64 `json:"vx"`
	Vy     float64 `json:"vy"`
	Alive  bool    `json:"alive"`
}

type Preset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Bodies      []Body `json:"bodies"`
}

type PresetSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BodyCount   int    `json:"body_count"`
}

func radiusFromMass(mass float64) float64 {
	const density = 2000.0
	m := math.Max(mass, 1e-12)
	return math.Cbrt((3.0 * m) / (4.0 * math.Pi * density))
}

func ListSummaries() []PresetSummary {
	all := getAll()
	out := make([]PresetSummary, len(all))
	for i, p := range all {
		out[i] = PresetSummary{
			ID:          p.ID,
			Name:        p.Name,
			Description: p.Description,
			BodyCount:   len(p.Bodies),
		}
	}
	return out
}

func GetByID(id string) (Preset, bool) {
	for _, p := range getAll() {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

func getAll() []Preset {
	return []Preset{
		binaryDance(),
		solarRing(),
		twinGalaxies(),
	}
}

// symmetric equal-mass binary stars + circumbinary planet
func binaryDance() Preset {
	starMass := 2.0e12
	sep := 2200.0
	// circular binary orbital speed: v = sqrt(G * M / (4 * r)) where separation = 2r
	vStar := math.Sqrt((G * starMass) / (4.0 * sep))

	planetDist := 6500.0
	planetMass := 5.0e8
	vPlanet := math.Sqrt((G * 2.0 * starMass) / planetDist)

	return Preset{
		ID:          "binary-stars",
		Name:        "Twin Binary Stars",
		Description: "Two equal-mass stars orbiting their shared barycenter with an outer planet.",
		Bodies: []Body{
			{ID: 1, Mass: starMass, Radius: radiusFromMass(starMass), X: -sep, Y: 0, Vx: 0, Vy: -vStar, Alive: true},
			{ID: 2, Mass: starMass, Radius: radiusFromMass(starMass), X: sep, Y: 0, Vx: 0, Vy: vStar, Alive: true},
			{ID: 3, Mass: planetMass, Radius: radiusFromMass(planetMass), X: 0, Y: planetDist, Vx: vPlanet, Vy: 0, Alive: true},
		},
	}
}

// central star with 12 ring satellites
func solarRing() Preset {
	centerMass := 3.0e12
	bodies := []Body{
		{ID: 1, Mass: centerMass, Radius: radiusFromMass(centerMass), X: 0, Y: 0, Vx: 0, Vy: 0, Alive: true},
	}
	for i := 0; i < 12; i++ {
		angle := (2.0 * math.Pi * float64(i)) / 12.0
		r := 2600.0 + float64(i%3)*1200.0
		v := math.Sqrt((G * centerMass) / r)
		m := 5.0e8
		bodies = append(bodies, Body{
			ID:     i + 2,
			Mass:   m,
			Radius: radiusFromMass(m),
			X:      r * math.Cos(angle),
			Y:      r * math.Sin(angle),
			Vx:     -v * math.Sin(angle),
			Vy:     v * math.Cos(angle),
			Alive:  true,
		})
	}
	return Preset{
		ID:          "solar-ring",
		Name:        "Keplerian Ring System",
		Description: "12 satellites across 3 orbital shells around a central star.",
		Bodies:      bodies,
	}
}

// two colliding mini-galaxies
func twinGalaxies() Preset {
	bodies := make([]Body, 0, 122)
	id := 1
	addDisk := func(cx, cy, vx0, vy0 float64, spin float64, count int) {
		coreMass := 5.0e12
		bodies = append(bodies, Body{
			ID: id, Mass: coreMass, Radius: radiusFromMass(coreMass),
			X: cx, Y: cy, Vx: vx0, Vy: vy0, Alive: true,
		})
		id++
		for i := 0; i < count; i++ {
			t := float64(i) / float64(count)
			r := 2200.0 + t*3400.0
			theta := float64(i) * 2.39996 // golden angle spiral spacing
			v := math.Sqrt((G * coreMass) / r)
			starM := 5.0e7
			bodies = append(bodies, Body{
				ID: id, Mass: starM, Radius: radiusFromMass(starM),
				X: cx + r*math.Cos(theta), Y: cy + r*math.Sin(theta),
				Vx:    vx0 + spin*(-v*math.Sin(theta)),
				Vy:    vy0 + spin*(v*math.Cos(theta)),
				Alive: true,
			})
			id++
		}
	}

	addDisk(-7500, -2200, 0.25, 0.06, 1.0, 60)
	addDisk(7500, 2200, -0.25, -0.06, -1.0, 60)

	return Preset{
		ID:          "twin-galaxies",
		Name:        "Twin Galaxy Collision",
		Description: "Two counter-rotating spiral disks on a grazing collision course (122 bodies).",
		Bodies:      bodies,
	}
}
