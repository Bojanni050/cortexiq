package webui

// The small drawing of the knowledge graph on a memoryspace page. It is made on
// the server, so the page needs no script.

import (
	"math"

	"github.com/Bojanni050/cortexiq/internal/brain"
)

const (
	graphWidth  = 320.0
	graphHeight = 240.0
	graphMargin = 16.0
	// graphNodes is how many entities the drawing shows, the best connected first.
	graphNodes = 16
)

type graphDrawing struct {
	Nodes []drawnNode
	Edges []drawnEdge
	// Entities and Relations count the whole graph, not only what is drawn.
	Entities, Relations int
}

type drawnNode struct {
	X, Y, R float64
	Label   string
}

type drawnEdge struct{ X1, Y1, X2, Y2 float64 }

// drawGraph lays the graph out with a few hundred rounds of springs and
// repulsion. It starts from a circle, so the same graph always looks the same.
func drawGraph(g *brain.Graph) graphDrawing {
	d := graphDrawing{Entities: g.TotalNodes, Relations: g.TotalEdges}
	n := len(g.Nodes)
	if n == 0 {
		return d
	}
	at := make(map[string]int, n)
	x, y := make([]float64, n), make([]float64, n)
	for i, node := range g.Nodes {
		at[node.ID] = i
		angle := 2 * math.Pi * float64(i) / float64(n)
		x[i], y[i] = math.Cos(angle)*graphWidth/3, math.Sin(angle)*graphHeight/3
	}
	type link struct{ a, b int }
	var links []link
	for _, e := range g.Edges {
		a, okA := at[e.Source]
		b, okB := at[e.Target]
		if okA && okB && a != b {
			links = append(links, link{a, b})
		}
	}

	ideal := math.Sqrt(graphWidth * graphHeight / float64(n))
	dx, dy := make([]float64, n), make([]float64, n)
	const rounds = 300
	for round := range rounds {
		for i := range n {
			// A weak pull to the middle keeps unconnected parts in view.
			dx[i], dy[i] = -x[i]*0.3, -y[i]*0.3
			for j := range n {
				if i == j {
					continue
				}
				vx, vy := x[i]-x[j], y[i]-y[j]
				dist := math.Max(math.Hypot(vx, vy), 0.1)
				push := ideal * ideal / dist
				dx[i] += vx / dist * push
				dy[i] += vy / dist * push
			}
		}
		for _, l := range links {
			vx, vy := x[l.a]-x[l.b], y[l.a]-y[l.b]
			dist := math.Max(math.Hypot(vx, vy), 0.1)
			pull := dist * dist / ideal
			dx[l.a] -= vx / dist * pull
			dy[l.a] -= vy / dist * pull
			dx[l.b] += vx / dist * pull
			dy[l.b] += vy / dist * pull
		}
		step := ideal / 2 * (1 - float64(round)/rounds)
		for i := range n {
			if move := math.Hypot(dx[i], dy[i]); move > 0 {
				x[i] += dx[i] / move * math.Min(move, step)
				y[i] += dy[i] / move * math.Min(move, step)
			}
		}
	}

	// Stretch what came out over the whole drawing.
	minX, maxX, minY, maxY := x[0], x[0], y[0], y[0]
	for i := range n {
		minX, maxX = math.Min(minX, x[i]), math.Max(maxX, x[i])
		minY, maxY = math.Min(minY, y[i]), math.Max(maxY, y[i])
	}
	place := func(v, low, high, size float64) float64 {
		if high-low < 1 {
			return size / 2
		}
		return math.Round((graphMargin+(v-low)/(high-low)*(size-2*graphMargin))*10) / 10
	}
	for i, node := range g.Nodes {
		x[i], y[i] = place(x[i], minX, maxX, graphWidth), place(y[i], minY, maxY, graphHeight)
		d.Nodes = append(d.Nodes, drawnNode{X: x[i], Y: y[i], R: math.Min(4+float64(node.Degree), 12), Label: node.Label})
	}
	for _, l := range links {
		d.Edges = append(d.Edges, drawnEdge{X1: x[l.a], Y1: y[l.a], X2: x[l.b], Y2: y[l.b]})
	}
	return d
}
